package knowledge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"charlotte/internal/sites"
)

var errEmbedding = errors.New("knowledge: embedding unavailable")

// Ref names the vector space of a site. Vectors of different spaces are never compared.
func Ref(s sites.Site) string { return fmt.Sprintf("%s:%s:%d", s.ID, s.Model, s.Dimensions) }

// Embed returns the vector of text as a pgvector literal.
func Embed(ctx context.Context, site sites.Site, text string) (string, error) {
	body, err := json.Marshal(map[string]string{"model": site.Model, "input": text, "encoding_format": "float"})
	if err != nil {
		return "", errEmbedding
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(site.Endpoint, "/")+"/embeddings", bytes.NewReader(body))
	if err != nil {
		return "", errEmbedding
	}
	req.Header.Set("Content-Type", "application/json")
	if site.Credential != "" {
		req.Header.Set("Authorization", "Bearer "+site.Credential)
	}
	res, err := sites.Client().Do(req)
	if err != nil {
		return "", errEmbedding
	}
	defer res.Body.Close()
	const limit = 4 << 20
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || res.StatusCode != http.StatusOK || len(data) > limit {
		return "", errEmbedding
	}
	var out struct {
		Data []struct {
			// Values that are not finite in single precision fail to decode.
			Embedding []*float32 `json:"embedding"`
		} `json:"data"`
	}
	if json.Unmarshal(data, &out) != nil || len(out.Data) != 1 || len(out.Data[0].Embedding) != site.Dimensions {
		return "", errEmbedding
	}
	values := make([]string, site.Dimensions)
	norm := 0.0
	for i, v := range out.Data[0].Embedding {
		if v == nil {
			return "", errEmbedding
		}
		norm += float64(*v) * float64(*v)
		values[i] = strconv.FormatFloat(float64(*v), 'g', -1, 32)
	}
	// A zero vector has no direction to compare.
	if norm == 0 {
		return "", errEmbedding
	}
	return "[" + strings.Join(values, ",") + "]", nil
}
