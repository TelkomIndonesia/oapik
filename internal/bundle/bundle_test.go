package bundle

import (
	"os"
	"testing"

	"github.com/pb33f/libopenapi"
	"github.com/stretchr/testify/require"
)

func TestBundle(t *testing.T) {
	src := "./testdata/profile/profile.yml"
	bytes, err := File(src)
	require.NoError(t, err)
	err = os.WriteFile("testoutput/profile.yml", []byte(bytes), 0o644)
	require.NoError(t, err)
	require.Contains(t, string(bytes), "securitySchemes:")
	require.Contains(t, string(bytes), "ApiKeyAuth:")
	require.Contains(t, string(bytes), "name: X-API-Key")
	doc, err := libopenapi.NewDocument(bytes)
	require.NoError(t, err)
	_, err = doc.BuildV3Model()
	require.NoError(t, err)
}
