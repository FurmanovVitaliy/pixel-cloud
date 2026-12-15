package panel

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/adapters/authadmin"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/adapters/ownerdir"
)

// authClient is what the panel asks of auth's admin API.
type authClient interface {
	Users(ctx context.Context) ([]authadmin.User, error)
	LoginSessions(ctx context.Context) ([]authadmin.LoginSession, error)
	RevokeLoginSession(ctx context.Context, id string) error
	SetBlocked(ctx context.Context, userID int64, blocked bool) error
	CreateInvite(ctx context.Context, role int32) (authadmin.CreatedInvite, error)
	Invites(ctx context.Context) ([]authadmin.Invite, error)
	RevokeInvite(ctx context.Context, id int64) error
	DeleteUser(ctx context.Context, userID int64) error
}

const roleAdmin int32 = 1

// errLastAdmin and errGone end a deletion before it starts.
var (
	errLastAdmin = errors.New("the last ADMIN who can log in is not deleted: the account page would have nobody to invite")
	errGone      = errors.New("no such user")
)

// withAuth runs call with auth's admin API; a call failed on the way drops the connection.
func (s *Server) withAuth(ctx context.Context, call func(context.Context, authClient) error) error {
	ctx, cancel := context.WithTimeout(ctx, hubTimeout)
	defer cancel()

	a, err := s.auth(ctx)
	if err != nil {
		return err
	}

	if err := call(ctx, a); err != nil {
		s.authConn.forget(err)
		return err
	}

	return nil
}

// pageError is what a page says when auth is out of reach.
func pageError(data map[string]any, err error) {
	if errors.Is(err, ownerdir.ErrNoVPS) {
		data["NoVPS"] = true
	} else if err != nil {
		data["Failed"] = err.Error()
	}
}

func formID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PostFormValue("id"), 10, 64)
	return id, err == nil && id > 0
}

func (s *Server) usersPage(w http.ResponseWriter, r *http.Request) {
	data := map[string]any{}

	type row struct {
		authadmin.User
		Logins int
	}

	var rows []row

	err := s.withAuth(r.Context(), func(ctx context.Context, a authClient) error {
		users, err := a.Users(ctx)
		if err != nil {
			return err
		}

		logins, err := a.LoginSessions(ctx)
		if err != nil {
			return err
		}

		live := map[int64]int{}

		for i := range logins {
			if !logins[i].Revoked {
				live[logins[i].UserID]++
			}
		}

		for _, u := range users {
			rows = append(rows, row{User: u, Logins: live[u.ID]})
		}

		return nil
	})
	pageError(data, err)
	data["Users"] = rows
	s.show(w, "users", data)
}

// blockUser blocks a user, ending their logins and so their game, or lets them in again.
func (s *Server) blockUser(w http.ResponseWriter, r *http.Request) {
	id, ok := formID(r)
	if !ok {
		s.part(w, "error", "no such user")
		return
	}

	blocked := r.PostFormValue("blocked") == "yes"
	action := map[bool]string{true: "block", false: "unblock"}[blocked]

	err := s.withAuth(r.Context(), func(ctx context.Context, a authClient) error { return a.SetBlocked(ctx, id, blocked) })
	if err != nil {
		s.fail(w, entry{Action: action, User: id}, err)
		return
	}

	s.record(w, entry{Action: action, User: id})

	if blocked {
		s.part(w, "saved", fmt.Sprintf("User #%d is blocked: their logins ended, and a game in progress stops within half a minute.", id))
	} else {
		s.part(w, "saved", fmt.Sprintf("User #%d can log in again.", id))
	}
}

// deleteUser deletes an account as the invite command's -delete does: the user is blocked,
// their copy in the hub goes, then the account. Each step may be run again.
func (s *Server) deleteUser(w http.ResponseWriter, r *http.Request) { //nolint:gocyclo // handler mirrors the protocol state machine; too mechanical to split
	id, ok := formID(r)
	if !ok {
		s.part(w, "error", "no such user")
		return
	}

	ctx := r.Context()
	step := "list the users"

	err := s.withAuth(ctx, func(ctx context.Context, a authClient) error {
		users, err := a.Users(ctx)
		if err != nil {
			return err
		}
		// Another ADMIN who can log in has to stay: the panel itself blocks the user first.
		others, target := 0, authadmin.User{}

		for _, u := range users {
			if u.Role == roleAdmin && !u.Blocked && u.ID != id {
				others++
			}

			if u.ID == id {
				target = u
			}
		}

		if target.ID == 0 {
			return errGone
		}

		if target.Role == roleAdmin && others == 0 {
			return errLastAdmin
		}

		step = "block the user"

		return a.SetBlocked(ctx, id, true)
	})
	if err == nil {
		step = "delete the player's copy in the hub"
		hubCtx, cancel := context.WithTimeout(ctx, hubTimeout)

		hub, herr := s.hub(hubCtx)
		if herr == nil {
			if herr = hub.DeleteSaves(hubCtx, id); herr != nil {
				s.hubConn.forget(herr)
			}
		}

		cancel()

		err = herr
	}

	if err == nil {
		step = "delete the account"
		err = s.withAuth(ctx, func(ctx context.Context, a authClient) error { return a.DeleteUser(ctx, id) })
	}

	switch {
	case errors.Is(err, errGone):
		// A deletion whose answer was lost: its last step deleted the record, after the copy.
		s.part(w, "saved", fmt.Sprintf("User #%d is already deleted.", id))
		return
	case errors.Is(err, errLastAdmin):
		s.fail(w, entry{Action: "delete-user", User: id}, err)
		return
	case err != nil:
		s.record(w, entry{Action: "delete-user", User: id, Error: step + ": " + err.Error()})
		s.part(w, "delete-failed", map[string]any{
			"ID": id, "Step": step, "Error": err.Error(),
			"Started": step != "list the users", "Blocked": step != "list the users" && step != "block the user",
		})

		return
	}

	s.record(w, entry{Action: "delete-user", User: id})
	s.part(w, "saved", fmt.Sprintf("User #%d is deleted, with their copy in the hub.", id))
}

// loginLine is one device session with the account's email, when auth could open it.
type loginLine struct {
	authadmin.LoginSession
	Email string
}

// loginGroup is one account's sessions, newest activity first inside the group.
type loginGroup struct {
	Label   string
	UserID  int64
	Live    int
	Revoked int
	Last    time.Time
	Rows    []loginLine
}

// groupLogins gathers sessions by email. An email that does not open stays under #id, so two
// such accounts are not folded together. Groups are ordered by the newest session.
func groupLogins(rows []loginLine) []loginGroup {
	if len(rows) == 0 {
		return nil
	}

	index := map[string]int{}

	var groups []loginGroup

	for i := range rows {
		label := rows[i].Email
		if label == "" {
			label = fmt.Sprintf("#%d", rows[i].UserID)
		}

		n, ok := index[label]
		if !ok {
			n = len(groups)
			index[label] = n
			groups = append(groups, loginGroup{Label: label, UserID: rows[i].UserID})
		}

		groups[n].Rows = append(groups[n].Rows, rows[i])

		if rows[i].Revoked {
			groups[n].Revoked++
		} else {
			groups[n].Live++
		}

		if rows[i].LastActive.After(groups[n].Last) {
			groups[n].Last = rows[i].LastActive
		}
	}

	for i := range groups {
		slices.SortFunc(groups[i].Rows, func(a, b loginLine) int {
			return b.LastActive.Compare(a.LastActive)
		})
	}

	slices.SortFunc(groups, func(a, b loginGroup) int {
		if c := b.Last.Compare(a.Last); c != 0 {
			return c
		}

		return strings.Compare(a.Label, b.Label)
	})

	return groups
}

func (s *Server) loginsPage(w http.ResponseWriter, r *http.Request) {
	data := map[string]any{}

	var rows []loginLine

	err := s.withAuth(r.Context(), func(ctx context.Context, a authClient) error {
		users, err := a.Users(ctx)
		if err != nil {
			return err
		}

		emails := map[int64]string{}
		for _, u := range users {
			emails[u.ID] = u.Email
		}

		logins, err := a.LoginSessions(ctx)
		if err != nil {
			return err
		}

		for i := range logins {
			rows = append(rows, loginLine{LoginSession: logins[i], Email: emails[logins[i].UserID]})
		}

		return nil
	})
	pageError(data, err)
	data["Groups"] = groupLogins(rows)
	s.show(w, "logins", data)
}

func (s *Server) revokeLogin(w http.ResponseWriter, r *http.Request) {
	id := r.PostFormValue("id")
	if id == "" || len(id) > 128 {
		s.part(w, "error", "no such login")
		return
	}

	err := s.withAuth(r.Context(), func(ctx context.Context, a authClient) error { return a.RevokeLoginSession(ctx, id) })
	if err != nil {
		s.fail(w, entry{Action: "revoke-login"}, err)
		return
	}

	s.record(w, entry{Action: "revoke-login"})
	s.part(w, "saved", "The login is revoked: that device has to log in again.")
}

// revokeUserLogins revokes every live login of one account: auth has no call for it, so each
// is revoked in turn; one that fails does not stop the others.
func (s *Server) revokeUserLogins(w http.ResponseWriter, r *http.Request) {
	userID, ok := formID(r)
	if !ok {
		s.part(w, "error", "no such user")
		return
	}

	revoked := 0

	err := s.withAuth(r.Context(), func(ctx context.Context, a authClient) error {
		sessions, err := a.LoginSessions(ctx)
		if err != nil {
			return err
		}

		var errs []error

		for i := range sessions {
			if sessions[i].UserID != userID || sessions[i].Revoked {
				continue
			}

			if err := a.RevokeLoginSession(ctx, sessions[i].ID); err != nil {
				errs = append(errs, err)
				continue
			}

			revoked++
		}

		return errors.Join(errs...)
	})

	e := entry{Action: "revoke-logins", User: userID}
	if err != nil {
		s.fail(w, e, fmt.Errorf("%d revoked, the rest not: %w", revoked, err))
		return
	}

	s.record(w, e)
	s.part(w, "saved", fmt.Sprintf("%d login(s) of user #%d revoked: those devices have to log in again.", revoked, userID))
}

func (s *Server) invitesPage(w http.ResponseWriter, r *http.Request) {
	data := map[string]any{}

	var invites []authadmin.Invite

	err := s.withAuth(r.Context(), func(ctx context.Context, a authClient) error {
		var err error

		invites, err = a.Invites(ctx)

		return err
	})
	pageError(data, err)
	data["Invites"] = invites
	s.show(w, "invites", data)
}

// createInvite makes an invite and shows its code once; the panel keeps it nowhere.
func (s *Server) createInvite(w http.ResponseWriter, r *http.Request) {
	role, err := strconv.ParseInt(r.PostFormValue("role"), 10, 32)
	if err != nil || (role != 0 && role != int64(roleAdmin)) {
		s.part(w, "error", "the role is USER or ADMIN")
		return
	}

	var created authadmin.CreatedInvite

	err = s.withAuth(r.Context(), func(ctx context.Context, a authClient) error {
		var cErr error

		created, cErr = a.CreateInvite(ctx, int32(role)) //nolint:gosec // value is bounded by the protocol; conversion is intentional

		return cErr
	})
	if err != nil {
		s.fail(w, entry{Action: "invite"}, err)
		return
	}

	s.record(w, entry{Action: "invite", Invite: created.ID, Role: map[bool]string{true: "ADMIN", false: "USER"}[role == int64(roleAdmin)]})
	s.part(w, "invite-created", map[string]any{"Invite": created, "Admin": role == int64(roleAdmin)})
}

func (s *Server) revokeInvite(w http.ResponseWriter, r *http.Request) {
	id, ok := formID(r)
	if !ok {
		s.part(w, "error", "no such invite")
		return
	}

	err := s.withAuth(r.Context(), func(ctx context.Context, a authClient) error { return a.RevokeInvite(ctx, id) })
	if err != nil {
		s.fail(w, entry{Action: "revoke-invite", Invite: id}, err)
		return
	}

	s.record(w, entry{Action: "revoke-invite", Invite: id})
	s.part(w, "saved", "The invite is revoked.")
}
