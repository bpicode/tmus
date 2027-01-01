package errorview

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestModelSetErr(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want string
	}{
		{name: "no error"},
		{name: "single error", err: errors.New("oops"), want: "❌ oops"},
		{
			name: "joined errors",
			err:  errors.Join(errors.New("err1"), errors.New("err2")),
			want: "❌ err1 err2\n    → err1\n    → err2",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := New(Styles{})
			m.SetErr(tt.err)
			assert.Equal(t, tt.err != nil, m.HasErr())
			assert.Equal(t, tt.want, m.View())
		})
	}
}
