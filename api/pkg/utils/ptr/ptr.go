package ptr

func PointerOf[T any](v T) *T {
	return &v
}

func ExtractPointerOrDefault[T any](v *T) T {
	var result T

	if v == nil {
		return result
	}
	result = *v

	return result
}
