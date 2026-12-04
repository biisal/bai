package utils

func OriginalOrFallback[T comparable](original T, fallback T) T {
	var zero T
	if original == zero {
		return fallback
	}
	return original
}
