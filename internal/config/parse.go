package config

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

var (
	errNotBoolean    = errors.New("must be either true or false")
	errNotOneOf      = errors.New("is not an allowed value")
	errNotURL        = errors.New("must be a valid URL")
	errNotAllowedURI = errors.New("has a scheme that is not allowed")
	errRequired      = errors.New("is required")
	errNotDuration   = errors.New("must be a duration of at least")
	errNotRatio      = errors.New("must be a number from 0 to 1")
	errNotPositive   = errors.New("must be a whole number of at least 1")
)

// lookupFunc has the same shape as os.LookupEnv.
type lookupFunc func(key string) (string, bool)

// loader reads typed values and collects every problem, so one startup
// failure reports all misconfigured variables at once.
type loader struct {
	lookup lookupFunc
	errs   []error
}

func (l *loader) fail(name string, err error) {
	l.errs = append(l.errs, fmt.Errorf("%s %w", name, err))
}

// str returns the variable or fallback when it is unset.
func (l *loader) str(name, fallback string) string {
	if v, ok := l.lookup(name); ok {
		return v
	}

	return fallback
}

// required returns the variable, which must not be blank.
func (l *loader) required(name string) string {
	v := l.str(name, "")
	if strings.TrimSpace(v) == "" {
		l.fail(name, errRequired)
	}

	return v
}

// duration accepts Go durations, such as 1.5s, of at least minimum.
func (l *loader) duration(
	name string,
	fallback, minimum time.Duration,
) time.Duration {
	raw, ok := l.lookup(name)
	if !ok {
		return fallback
	}

	d, err := time.ParseDuration(raw)
	if err != nil || d < minimum {
		l.fail(name, fmt.Errorf("%w %s", errNotDuration, minimum))

		return fallback
	}

	return d
}

// positive accepts a whole number of at least 1.
func (l *loader) positive(name string, fallback int) int {
	raw, ok := l.lookup(name)
	if !ok {
		return fallback
	}

	v, err := strconv.Atoi(raw)
	if err != nil || v < 1 {
		l.fail(name, errNotPositive)

		return fallback
	}

	return v
}

// ratio accepts a number from 0 to 1.
func (l *loader) ratio(name string, fallback float64) float64 {
	raw, ok := l.lookup(name)
	if !ok {
		return fallback
	}

	v, err := strconv.ParseFloat(raw, 64)
	// The negation also rejects NaN.
	if err != nil || !(v >= 0 && v <= 1) {
		l.fail(name, errNotRatio)

		return fallback
	}

	return v
}

// oneOf returns the variable (or fallback when unset) if it is in allowed.
func (l *loader) oneOf(name, fallback string, allowed ...string) string {
	v := l.str(name, fallback)
	if slices.Contains(allowed, v) {
		return v
	}
	l.fail(name, fmt.Errorf("%w: %s", errNotOneOf, strings.Join(allowed, ", ")))

	return fallback
}

// boolean accepts only "true" or "false".
func (l *loader) boolean(name string, fallback bool) bool {
	raw, ok := l.lookup(name)
	if !ok {
		return fallback
	}

	switch raw {
	case "true":
		return true
	case "false":
		return false
	default:
		l.fail(name, errNotBoolean)

		return fallback
	}
}

// optionalURL returns the variable, which must use one of schemes.
// An unset or empty variable yields "".
func (l *loader) optionalURL(name string, schemes ...string) string {
	raw, ok := l.lookup(name)
	if !ok || strings.TrimSpace(raw) == "" {
		return ""
	}

	return l.checkURL(name, raw, schemes)
}

func (l *loader) checkURL(name, raw string, schemes []string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		l.fail(name, errNotURL)

		return ""
	}
	if slices.Contains(schemes, u.Scheme) {
		return raw
	}
	l.fail(
		name,
		fmt.Errorf("%w: %s", errNotAllowedURI, strings.Join(schemes, ", ")),
	)

	return ""
}
