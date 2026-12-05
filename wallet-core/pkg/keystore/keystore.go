package keystore

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"

	"github.com/oxcoin/wallet-core/pkg/secrets"
	"golang.org/x/crypto/argon2"
)

const (
	FormatVersion = 1
	ArgonTime     = 3
	ArgonMemoryKB = 64 * 1024
	ArgonThreads  = 4
	KeyLen        = 32
)

var (
	ErrEmptyPassword = errors.New("keystore: password must not be empty")
	ErrInvalidFormat = errors.New("keystore: invalid encrypted backup format")
	ErrDecryptFailed = errors.New("keystore: decryption failed (wrong password or tampered data)")
)

// EncryptedBackup represents a versioned Argon2id + AES-256-GCM wallet backup.
type EncryptedBackup struct {
	Version    int    `json:"version"`
	KDF        string `json:"kdf"`
	Cipher     string `json:"cipher"`
	SaltB64    string `json:"salt_b64"`
	NonceB64   string `json:"nonce_b64"`
	CipherB64  string `json:"ciphertext_b64"`
	Time       uint32 `json:"argon2_time"`
	MemoryKB   uint32 `json:"argon2_memory_kb"`
	Threads    uint8  `json:"argon2_threads"`
}

// EncryptMnemonic encrypts a BIP39 mnemonic using Argon2id + AES-256-GCM.
func EncryptMnemonic(mnemonic, password secrets.SecretString) ([]byte, error) {
	if password.IsEmpty() {
		return nil, ErrEmptyPassword
	}
	salt := make([]byte, 16)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return nil, err
	}
	nonce := make([]byte, 12)
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}

	pwBytes := []byte(password.Expose())
	key := argon2.IDKey(pwBytes, salt, ArgonTime, ArgonMemoryKB, ArgonThreads, KeyLen)
	secrets.ZeroBytes(pwBytes)
	defer secrets.ZeroBytes(key)

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	plain := []byte(mnemonic.Expose())
	ciphertext := gcm.Seal(nil, nonce, plain, []byte("oxcoin-keystore-v1"))
	secrets.ZeroBytes(plain)

	backup := EncryptedBackup{
		Version:   FormatVersion,
		KDF:       "argon2id",
		Cipher:    "aes-256-gcm",
		SaltB64:   base64.StdEncoding.EncodeToString(salt),
		NonceB64:  base64.StdEncoding.EncodeToString(nonce),
		CipherB64: base64.StdEncoding.EncodeToString(ciphertext),
		Time:      ArgonTime,
		MemoryKB:  ArgonMemoryKB,
		Threads:   ArgonThreads,
	}
	return json.MarshalIndent(backup, "", "  ")
}

// DecryptMnemonic decrypts an EncryptedBackup JSON payload and returns a SecretString.
func DecryptMnemonic(rawJSON []byte, password secrets.SecretString) (secrets.SecretString, error) {
	if password.IsEmpty() {
		return secrets.SecretString{}, ErrEmptyPassword
	}
	var backup EncryptedBackup
	if err := json.Unmarshal(rawJSON, &backup); err != nil {
		return secrets.SecretString{}, ErrInvalidFormat
	}
	if backup.Version != FormatVersion || backup.KDF != "argon2id" || backup.Cipher != "aes-256-gcm" {
		return secrets.SecretString{}, ErrInvalidFormat
	}

	salt, err := base64.StdEncoding.DecodeString(backup.SaltB64)
	if err != nil || len(salt) != 16 {
		return secrets.SecretString{}, ErrInvalidFormat
	}
	nonce, err := base64.StdEncoding.DecodeString(backup.NonceB64)
	if err != nil || len(nonce) != 12 {
		return secrets.SecretString{}, ErrInvalidFormat
	}
	ciphertext, err := base64.StdEncoding.DecodeString(backup.CipherB64)
	if err != nil || len(ciphertext) == 0 {
		return secrets.SecretString{}, ErrInvalidFormat
	}

	pwBytes := []byte(password.Expose())
	key := argon2.IDKey(pwBytes, salt, backup.Time, backup.MemoryKB, backup.Threads, KeyLen)
	secrets.ZeroBytes(pwBytes)
	defer secrets.ZeroBytes(key)

	block, err := aes.NewCipher(key)
	if err != nil {
		return secrets.SecretString{}, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return secrets.SecretString{}, err
	}

	plain, err := gcm.Open(nil, nonce, ciphertext, []byte("oxcoin-keystore-v1"))
	if err != nil {
		return secrets.SecretString{}, ErrDecryptFailed
	}
	res := secrets.NewSecretString(string(plain))
	secrets.ZeroBytes(plain)
	return res, nil
}

