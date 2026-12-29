package stepreferences

import (
	"maps"
	"slices"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

const nameOpen = "${"

func StepReferences(
	steps []step.Step,
) map[string]struct{} {
	return namesOf(steps, whole)
}

func InnermostReferences(
	steps []step.Step,
) map[string]struct{} {
	return namesOf(steps, innermost)
}

func namesOf(
	steps []step.Step,
	nameIn func(opened string) string,
) map[string]struct{} {
	names := make(map[string]struct{})
	for _, text := range textsOf(steps) {
		addText(text, names, nameIn)
	}
	delete(names, "")
	return names
}

func textsOf(
	steps []step.Step,
) (texts []string) {
	fields := []step.Overrideable[string]{}
	for _, s := range steps {
		fields = append(fields, fieldsOf(s)...)
	}
	for _, field := range fields {
		texts = slices.AppendSeq(append(texts, field.Default), maps.Values(field.OSArch))
	}
	return texts
}

func fieldsOf(
	s step.Step,
) []step.Overrideable[string] {
	switch typed := s.(type) {
	case step.RunStep:
		return []step.Overrideable[string]{typed.Command}
	case step.FetchStep:
		return []step.Overrideable[string]{typed.URL, typed.To, typed.Checksum}
	case step.ExtractStep:
		return []step.Overrideable[string]{typed.From, typed.To}
	case step.PortableStep:
		return []step.Overrideable[string]{typed.From, typed.To}
	}
	return nil
}

func addText(
	text string,
	names map[string]struct{},
	nameIn func(opened string) string,
) {
	_, rest, opened := strings.Cut(text, nameOpen)
	name, after, closed := strings.Cut(rest, "}")
	if !opened || !closed {
		return
	}
	names[nameIn(name)] = struct{}{}
	addText(after, names, nameIn)
}

func whole(
	opened string,
) string {
	return opened
}

func innermost(
	opened string,
) string {
	return opened[strings.LastIndex(nameOpen+opened, nameOpen):]
}
