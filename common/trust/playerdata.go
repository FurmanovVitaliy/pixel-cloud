package trust

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math/big"
)

// A player's data goes to the hub sealed with the session's data key K_d. The
// archive is sealed in chunks so that hundreds of megabytes never sit in memory at once:
//
//	header: "PCA1" | 8-byte random archive id
//	chunk:  4-byte big-endian sealed length | AES-256-GCM(chunk)
//
// Each chunk's nonce is the archive id and its index; its associated data binds the player, the
// archive's version, the index and whether it is the last chunk, so chunks cannot be swapped,
// reordered, cut off or moved to another player's or an older archive. A data key seals several
// uploads of one session: the random archive id keeps their nonces apart.

// DataKeySize is the size of a data key K_d.
const DataKeySize = 32

const (
	archiveMagic  = "PCA1"
	archiveIDSize = 8
	// archiveChunk is how much plain data one chunk carries.
	archiveChunk = 64 << 10
	gcmTagSize   = 16
)

// Errors of the player's data.
var (
	ErrArchiveDamaged = errors.New("the player's archive is damaged, cut off or not this player's")
	ErrKeyWrapDamaged = errors.New("the wrapped data key does not open with this device's key")
)

// ArchiveVersion names one archive of a player: the browser does not take one older than it
// has seen.
type ArchiveVersion struct {
	Player  string
	Version uint64
}

// NewDataKey makes a data key K_d.
func NewDataKey() ([]byte, error) {
	key := make([]byte, DataKeySize)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}

	return key, nil
}

func newGCM(key []byte) (cipher.AEAD, error) {
	if len(key) != DataKeySize {
		return nil, fmt.Errorf("a key is %d bytes, not %d", DataKeySize, len(key))
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}

	return cipher.NewGCM(block)
}

func chunkNonce(id []byte, index uint32) []byte {
	nonce := make([]byte, 0, 12)
	nonce = append(nonce, id...)

	return binary.BigEndian.AppendUint32(nonce, index)
}

func chunkData(v ArchiveVersion, index uint32, last bool) []byte {
	var ad bytes.Buffer

	ad.WriteString("pixel-cloud archive v1\x00")
	ad.WriteString(v.Player)
	ad.WriteByte(0)
	_ = binary.Write(&ad, binary.BigEndian, v.Version)
	_ = binary.Write(&ad, binary.BigEndian, index)

	if last {
		ad.WriteByte(1)
	} else {
		ad.WriteByte(0)
	}

	return ad.Bytes()
}

// SealArchive seals the plain archive read from r into w with the data key.
func SealArchive(w io.Writer, r io.Reader, key []byte, v ArchiveVersion) error {
	gcm, err := newGCM(key)
	if err != nil {
		return err
	}

	id := make([]byte, archiveIDSize)
	if _, randErr := rand.Read(id); randErr != nil {
		return randErr
	}

	if _, writeErr := w.Write(append([]byte(archiveMagic), id...)); writeErr != nil {
		return writeErr
	}

	// One chunk is read ahead: a chunk is the last only when nothing follows it.
	cur, next := make([]byte, archiveChunk), make([]byte, archiveChunk)

	n, err := fill(r, cur)
	if err != nil {
		return err
	}

	for index := uint32(0); ; index++ {
		m, err := fill(r, next)
		if err != nil {
			return err
		}

		last := m == 0
		if err := writeChunk(w, gcm.Seal(nil, chunkNonce(id, index), cur[:n], chunkData(v, index, last))); err != nil {
			return err
		}

		if last {
			return nil
		}

		if index == ^uint32(0) {
			return errors.New("the player's archive is too large")
		}

		cur, next, n = next, cur, m
	}
}

// fill reads into buf as much as r has, up to its size; the end of r is not an error.
func fill(r io.Reader, buf []byte) (int, error) {
	n, err := io.ReadFull(r, buf)
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return n, nil
	}

	return n, err
}

func writeChunk(w io.Writer, sealed []byte) error {
	if err := binary.Write(w, binary.BigEndian, uint32(len(sealed))); err != nil { //nolint:gosec // G115: a chunk is far below 4 GiB
		return err
	}

	_, err := w.Write(sealed)

	return err
}

// OpenArchive opens an archive SealArchive made into w. It fails, having written what it could
// check so far, when a chunk is changed, missing or the archive is not this player's version;
// the caller discards w then.
func OpenArchive(w io.Writer, r io.Reader, key []byte, v ArchiveVersion) error {
	gcm, err := newGCM(key)
	if err != nil {
		return err
	}

	header := make([]byte, len(archiveMagic)+archiveIDSize)
	if _, readErr := io.ReadFull(r, header); readErr != nil || string(header[:len(archiveMagic)]) != archiveMagic {
		return ErrArchiveDamaged
	}

	id := header[len(archiveMagic):]

	cur, err := readChunk(r)
	if err != nil {
		return err
	}

	for index := uint32(0); ; index++ {
		next, err := readChunk(r)
		if err != nil {
			return err
		}

		last := next == nil

		plain, err := gcm.Open(nil, chunkNonce(id, index), cur, chunkData(v, index, last))
		if err != nil {
			return ErrArchiveDamaged
		}

		if _, err := w.Write(plain); err != nil {
			return err
		}

		if last {
			return nil
		}

		cur = next
	}
}

// readChunk reads one sealed chunk; nil at the end of the archive.
func readChunk(r io.Reader) ([]byte, error) {
	var size uint32

	if err := binary.Read(r, binary.BigEndian, &size); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, nil
		}

		return nil, ErrArchiveDamaged
	}

	if size < gcmTagSize || size > archiveChunk+gcmTagSize {
		return nil, ErrArchiveDamaged
	}

	chunk := make([]byte, size)
	if _, err := io.ReadFull(r, chunk); err != nil {
		return nil, ErrArchiveDamaged
	}

	return chunk, nil
}

// A data key is wrapped for each of a player's devices by the device's public key, so any of the
// player's browsers wraps it for all of them: ECDH P-256 with a one-time key, the
// shared secret through HKDF-SHA256 (salt: the one-time and the device's public keys, info: the
// purpose and the player), then AES-256-GCM:
//
//	one-time public key (65 bytes, uncompressed) | nonce (12) | sealed data key
//
// The player's browser does the same with WebCrypto.

// DevicePublicKeySize is the size of an uncompressed P-256 public key.
const DevicePublicKeySize = 65

func wrapInfo(player string) []byte {
	return []byte("pixel-cloud data key v1\x00" + player)
}

// recoveryChallengeInfo labels a recovery challenge wrapped for the recovery device: it
// never opens as a data key.
func recoveryChallengeInfo(player string) []byte {
	return []byte("pixel-cloud recovery challenge v1\x00" + player)
}

func wrapKey(shared, oneTime, device, info []byte) ([]byte, error) {
	salt := append(bytes.Clone(oneTime), device...)
	return hkdf.Key(sha256.New, shared, salt, string(info), DataKeySize)
}

// ParseDevicePublicKey reads a device's uncompressed P-256 public key.
func ParseDevicePublicKey(raw []byte) (*ecdh.PublicKey, error) {
	if len(raw) != DevicePublicKeySize {
		return nil, errors.New("a device key is an uncompressed P-256 public key")
	}

	return ecdh.P256().NewPublicKey(raw)
}

// WrapDataKey wraps the data key K_d for the device with the public key.
func WrapDataKey(device *ecdh.PublicKey, dataKey []byte, player string) ([]byte, error) {
	return wrapFor(device, dataKey, wrapInfo(player))
}

// WrapRecoveryChallenge wraps the hub's recovery challenge for the recovery device: only the
// recovery file's key opens it, not every device that holds the identity key.
func WrapRecoveryChallenge(device *ecdh.PublicKey, challenge []byte, player string) ([]byte, error) {
	return wrapFor(device, challenge, recoveryChallengeInfo(player))
}

func wrapFor(device *ecdh.PublicKey, secret, info []byte) ([]byte, error) {
	oneTime, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}

	shared, err := oneTime.ECDH(device)
	if err != nil {
		return nil, err
	}

	key, err := wrapKey(shared, oneTime.PublicKey().Bytes(), device.Bytes(), info)
	if err != nil {
		return nil, err
	}

	gcm, err := newGCM(key)
	if err != nil {
		return nil, err
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}

	out := append(oneTime.PublicKey().Bytes(), nonce...)

	return gcm.Seal(out, nonce, secret, info), nil
}

// UnwrapDataKey opens a data key WrapDataKey wrapped for the device with the private key.
func UnwrapDataKey(device *ecdh.PrivateKey, wrapped []byte, player string) ([]byte, error) {
	dataKey, err := unwrapWith(device, wrapped, wrapInfo(player))
	if err != nil || len(dataKey) != DataKeySize {
		return nil, ErrKeyWrapDamaged
	}

	return dataKey, nil
}

// UnwrapRecoveryChallenge opens a challenge WrapRecoveryChallenge wrapped for the recovery device.
func UnwrapRecoveryChallenge(device *ecdh.PrivateKey, wrapped []byte, player string) ([]byte, error) {
	return unwrapWith(device, wrapped, recoveryChallengeInfo(player))
}

func unwrapWith(device *ecdh.PrivateKey, wrapped, info []byte) ([]byte, error) {
	if len(wrapped) < DevicePublicKeySize+12+gcmTagSize {
		return nil, ErrKeyWrapDamaged
	}

	oneTime, err := ecdh.P256().NewPublicKey(wrapped[:DevicePublicKeySize])
	if err != nil {
		return nil, ErrKeyWrapDamaged
	}

	shared, err := device.ECDH(oneTime)
	if err != nil {
		return nil, ErrKeyWrapDamaged
	}

	key, err := wrapKey(shared, oneTime.Bytes(), device.PublicKey().Bytes(), info)
	if err != nil {
		return nil, err
	}

	gcm, err := newGCM(key)
	if err != nil {
		return nil, err
	}

	nonce, sealed := wrapped[DevicePublicKeySize:DevicePublicKeySize+12], wrapped[DevicePublicKeySize+12:]

	secret, err := gcm.Open(nil, nonce, sealed, info)
	if err != nil {
		return nil, ErrKeyWrapDamaged
	}

	return secret, nil
}

// A player's devices are signed by the player's identity key, an ECDSA P-256 key pair of the
// player's own: its public half is in the hub and pinned by the player's browsers,
// its private half is wrapped for each device like a data key. A browser wraps data keys only for
// devices the identity key signed, so neither the hub nor a stolen login can slip a device in.
// A revoked device knows the identity key's private half, so a revocation changes the key: the
// old key signs the revocation together with the new key, which signs the devices that stay;
// browsers follow the chain of such changes from the key they pinned. Signatures are WebCrypto's:
// r and s, 32 bytes each.

// IdentitySignatureSize is the size of an identity key's signature.
const IdentitySignatureSize = 64

// ParseIdentityKey reads a player's uncompressed P-256 identity public key.
func ParseIdentityKey(raw []byte) (*ecdsa.PublicKey, error) {
	// ecdh checks the point is on the curve; the coordinates follow the 0x04 prefix.
	if _, err := ParseDevicePublicKey(raw); err != nil {
		return nil, errors.New("an identity key is an uncompressed P-256 public key")
	}

	return &ecdsa.PublicKey{
		Curve: elliptic.P256(),
		X:     new(big.Int).SetBytes(raw[1:33]),
		Y:     new(big.Int).SetBytes(raw[33:65]),
	}, nil
}

// DeviceMessage is what the identity key signs to let a device in: the device's name and the login
// session of a browser's key are signed too, so the hub cannot pass one device off as another.
func DeviceMessage(player, kind, name, session string, publicKey []byte, credentialID string) []byte {
	var m bytes.Buffer

	m.WriteString("pixel-cloud device v1\x00")
	m.WriteString(player)
	m.WriteByte(0)
	m.WriteString(kind)
	m.WriteByte(0)
	m.WriteString(name)
	m.WriteByte(0)
	m.WriteString(session)
	m.WriteByte(0)
	m.WriteString(credentialID)
	m.WriteByte(0)
	m.Write(publicKey)

	return m.Bytes()
}

// RevokeMessage is what the old identity key signs to revoke a device and hand over to the new
// identity key.
func RevokeMessage(player, deviceID string, newIdentity []byte) []byte {
	m := []byte("pixel-cloud revoke v1\x00" + player + "\x00" + deviceID + "\x00")
	return append(m, newIdentity...)
}

// RecoveryMessage is what the identity key signs to reset the player's password: the
// hub's one-time challenge and the new login value, so a signature resets nothing else.
func RecoveryMessage(player string, challenge []byte, newPassword string) []byte {
	m := []byte("pixel-cloud recovery v1\x00" + player + "\x00")
	m = append(m, challenge...)

	return append(append(m, 0), newPassword...)
}

// VerifyIdentitySignature checks a signature of the identity key over message.
func VerifyIdentitySignature(identity *ecdsa.PublicKey, message, signature []byte) bool {
	if len(signature) != IdentitySignatureSize {
		return false
	}

	digest := sha256.Sum256(message)
	r, s := new(big.Int).SetBytes(signature[:32]), new(big.Int).SetBytes(signature[32:])

	return ecdsa.Verify(identity, digest[:], r, s)
}
