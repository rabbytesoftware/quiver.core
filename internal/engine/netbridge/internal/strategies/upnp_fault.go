package strategies

import (
	"errors"
	"fmt"
	"slices"

	"github.com/huin/goupnp/soap"
)

const (
	noFault             = 0
	noSuchEntry         = 714
	onlyPermanentLeases = 725
)

func faultCode(
	err error,
) int {
	fault, isFault := errors.AsType[*soap.SOAPFaultError](err)
	if !isFault {
		return noFault
	}
	return fault.Detail.UPnPError.Errorcode
}

func explain(
	refused []error,
) error {
	err := errors.Join(refused...)
	if err == nil {
		return nil
	}
	if slices.ContainsFunc(refused, mayHaveOpened) {
		return fmt.Errorf("%w: %w", ErrInDoubt, err)
	}
	if slices.ContainsFunc(refused, wantsPermanent) {
		return fmt.Errorf("%w: %w", ErrOnlyPermanent, err)
	}
	return err
}

func mayHaveOpened(
	refusal error,
) bool {
	return !isFault(refusal)
}

func isFault(
	err error,
) bool {
	_, found := errors.AsType[*soap.SOAPFaultError](err)
	return found
}

func wantsPermanent(
	refusal error,
) bool {
	return faultCode(refusal) == onlyPermanentLeases
}
