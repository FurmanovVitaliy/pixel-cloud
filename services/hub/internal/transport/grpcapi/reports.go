package grpcapi

import (
	"context"
	"errors"

	"github.com/FurmanovVitaliy/go-structured-errors/apperror"
	pbadmin "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/admin"
	pb "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/reports"
	"google.golang.org/grpc/codes"
)

// ErrReportRefused means the report is not from a station this hub knows at its address, or too large.
var ErrReportRefused = apperror.New("hub-station-api", "API-040", "the session report is refused")

// WithReports makes the api keep the stations' reports of failed sessions.
func (h *hubStationAPI) WithReports(store *reports.Store) *hubStationAPI {
	h.reports = store
	return h
}

// PutSessionReport keeps a station's report of a failed session. Only a station this hub knows,
// calling from the address it registered from, sends one; it is kept under that station's name.
func (h *hubStationAPI) PutSessionReport(ctx context.Context, req *pb.SessionReport) (*pb.SessionReportStored, error) {
	if h.reports == nil {
		return nil, ErrReportRefused.WithGRPCCode(codes.Unimplemented)
	}

	name := stationName(ctx)
	if err := h.stations.CheckStationCaller(ctx, name, callerAddress(ctx)); err != nil {
		return nil, ErrReportRefused.WithGRPCCode(codes.PermissionDenied)
	}

	r := reports.Report{
		Station: name, SessionID: req.GetSessionId(), Game: req.GetGame(), AppID: req.GetAppId(),
		Reason: req.GetReason(), Detail: req.GetDetail(), ExitCode: req.GetExitCode(), RanMs: req.GetRanMs(),
		Versions: req.GetVersions(),
	}
	for _, f := range req.GetFiles() {
		r.Files = append(r.Files, reports.File{Name: f.GetName(), Tail: string(f.GetTail())})
	}

	if _, err := h.reports.Put(r); err != nil {
		if errors.Is(err, reports.ErrInvalid) {
			return nil, ErrReportRefused.WithGRPCCode(codes.InvalidArgument)
		}

		return nil, ErrInternal.WithGRPCCode(codes.Internal)
	}

	return &pb.SessionReportStored{}, nil
}

func reportEntry(r reports.Report) *pbadmin.SessionReportEntry {
	return &pbadmin.SessionReportEntry{
		Id: r.ID, Station: r.Station, SessionId: r.SessionID, Game: r.Game, Reason: r.Reason,
		ExitCode: r.ExitCode, At: r.At.Unix(), RanMs: r.RanMs,
	}
}

// ListSessionReports lists the reports, the newest first, without their logs.
func (h *hubAdminAPI) ListSessionReports(_ context.Context, _ *pbadmin.ListSessionReportsRequest) (*pbadmin.ListSessionReportsResponse, error) {
	res := &pbadmin.ListSessionReportsResponse{}
	if h.reports == nil {
		return res, nil
	}

	list, err := h.reports.List()
	if err != nil {
		return nil, ErrInternal.WithGRPCCode(codes.Internal)
	}

	for i := range list {
		res.Reports = append(res.Reports, reportEntry(list[i]))
	}

	return res, nil
}

// GetSessionReport gives one report with its logs.
func (h *hubAdminAPI) GetSessionReport(_ context.Context, req *pbadmin.GetSessionReportRequest) (*pbadmin.GetSessionReportResponse, error) {
	if h.reports == nil {
		return nil, ErrReportNotFound.WithGRPCCode(codes.NotFound)
	}

	r, err := h.reports.Get(req.GetId())
	if errors.Is(err, reports.ErrNotFound) {
		return nil, ErrReportNotFound.WithGRPCCode(codes.NotFound)
	}

	if err != nil {
		return nil, ErrInternal.WithGRPCCode(codes.Internal)
	}

	res := &pbadmin.GetSessionReportResponse{Entry: reportEntry(r), Detail: r.Detail, Versions: r.Versions}
	for _, f := range r.Files {
		res.Files = append(res.Files, &pbadmin.SessionReportFile{Name: f.Name, Tail: []byte(f.Tail)})
	}

	return res, nil
}

// ErrReportNotFound means the owner asked for a report the hub does not keep.
var ErrReportNotFound = apperror.New("hub-admin-api", "API-041", "no such session report")
