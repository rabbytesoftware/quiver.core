package strategies

import (
	"fmt"
	"testing"

	"github.com/huin/goupnp/soap"
	"github.com/stretchr/testify/assert"
)

func fault(
	code int,
) error {
	refusal := &soap.SOAPFaultError{}
	refusal.Detail.UPnPError.Errorcode = code
	return refusal
}

func TestFaultCode(
	t *testing.T,
) {
	assert.Equal(t, noSuchEntry, faultCode(fmt.Errorf("read: %w", fault(714))))
	assert.Equal(t, noFault, faultCode(errNetwork))
	assert.Equal(t, noFault, faultCode(nil))
}

func TestExplain(
	t *testing.T,
) {
	conflict := fault(718)
	testCases := []struct {
		name    string
		refused []error
		want    []error
		inDoubt bool
	}{
		{name: "opened", refused: []error{nil, nil}},
		{name: "refused", refused: []error{conflict}, want: []error{conflict}},
		{name: "one of two", refused: []error{nil, conflict}, want: []error{conflict}, inDoubt: true},
		{name: "an answer that never came", refused: []error{errNetwork}, want: []error{errNetwork}, inDoubt: true},
		{name: "a router that only opens for good", refused: []error{fault(725), fault(725)}, want: []error{ErrOnlyPermanent}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assertRefusedFor(t, explain(tc.refused), tc.want, tc.inDoubt)
		})
	}
}
