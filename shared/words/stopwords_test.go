package words_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/jack-barr3tt/donna/shared/words"
)

func TestStopword(t *testing.T) {
	assert.True(t, words.Stopword("the"))
	assert.True(t, words.Stopword("with"))
	assert.False(t, words.Stopword("shop"))
	assert.False(t, words.Stopword("tesco"))
}
