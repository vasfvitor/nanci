package godanfsev2

import (
	"regexp"

	danfsev2 "github.com/wevertonj/go-danfse-v2"

	"github.com/vasfvitor/nanci/internal/danfse"
)

var (
	nfseRegex       = regexp.MustCompile(`(?i)(<nfse[\s>][\s\S]*?</nfse>)`)
	reeRepResRegex  = regexp.MustCompile(`(?s)<gReeRepRes>.*?</gReeRepRes>`)
	documentosRegex = regexp.MustCompile(`(?s)<documentos>.*?</documentos>`)
)

type adapter struct {
	inner danfsev2.DanfseRenderer
}

// New returns a DANFSe renderer backed by github.com/wevertonj/go-danfse-v2.
func New() danfse.Renderer {
	return &adapter{
		inner: danfsev2.NewDanfseRenderer(),
	}
}

func (a *adapter) Render(xmlData []byte) ([]byte, error) {
	if match := nfseRegex.Find(xmlData); match != nil {
		xmlData = match
	}
	return a.inner.Render(keepFirstDocumentos(xmlData))
}

// keepFirstDocumentos drops every <documentos> of IBSCBS/valores/gReeRepRes
// after the first. The v1.01 layout allows up to 1000 of them and v1.02 has
// no such group. go-danfse-v2 v1.0.0 lists the repeatable elements of v1.02
// and refuses any other repetition, so a v1.01 document with two documentos
// renders nothing. The library reads no field of this group, so the PDF is
// the same. Delete this when the library accepts the repetition:
// TestLibraryRefusesRepeatedDocumentos fails on that upgrade.
func keepFirstDocumentos(xmlData []byte) []byte {
	return reeRepResRegex.ReplaceAllFunc(xmlData, func(group []byte) []byte {
		first := true
		return documentosRegex.ReplaceAllFunc(group, func(documentos []byte) []byte {
			if first {
				first = false
				return documentos
			}
			return nil
		})
	})
}

var _ danfse.Renderer = (*adapter)(nil)
