package llm

import ()

func ptr[T any](v T) *T { return &v }
