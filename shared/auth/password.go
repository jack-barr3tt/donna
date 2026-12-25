package auth

import (
	"github.com/alexedwards/argon2id"
)

var passwordParams = &argon2id.Params{
	Memory:      64 * 1024,
	Iterations:  1,
	Parallelism: 4,
	SaltLength:  16,
	KeyLength:   32,
}

func hashPassword(password string) (string, error) {
	if len(password) < minPasswordLen {
		return "", ErrWeakPassword
	}

	return argon2id.CreateHash(password, passwordParams)
}

func verifyPassword(encoded, password string) error {
	ok, err := argon2id.ComparePasswordAndHash(password, encoded)
	if err != nil || !ok {
		return ErrInvalidPassword
	}

	return nil
}
