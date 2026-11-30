package custd

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

const appArchiveTestUUID = "0195f0a0-0000-4000-8000-000000000001"

func TestAppMessageArchiveMedia(t *testing.T) {
	image := []byte{0xff, 0xd8, 0xff, 0xd9}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tenant-human" {
			t.Error("archive media request did not use the tenant human credential")
		}
		switch r.Method {
		case http.MethodPut:
			if r.URL.Path != appMessagePath+"/"+appArchiveTestUUID+"/media" ||
				r.Header.Get("Content-Type") != "application/octet-stream" {
				t.Error("archive image upload did not send octet-stream to its message")
			}
			read := new(bytes.Buffer)
			if _, err := read.ReadFrom(r.Body); err != nil || !bytes.Equal(read.Bytes(), image) {
				t.Error("archive image upload changed the original bytes")
			}
			w.Header().Set("Content-Type", "application/json")
			if _, err := fmt.Fprintf(w, `{"mediaUuid":%q,"contentType":"image/jpeg","byteCount":4,"ocrStatus":"pending","thumbnail":{"status":"pending"}}`, appArchiveTestUUID); err != nil {
				t.Error(err)
			}
		case http.MethodGet:
			if r.URL.Path != appMessagePath+"/"+appArchiveTestUUID+"/media/"+appArchiveTestUUID {
				t.Error("archive image download used the wrong path")
			}
			w.Header().Set("Content-Type", "image/jpeg")
			if _, err := w.Write(image); err != nil {
				t.Error(err)
			}
		default:
			t.Errorf("unexpected HTTP method %s", r.Method)
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	t.Cleanup(server.Close)
	client := NewClient(&ClientConfig{BaseURL: server.URL, APIKey: "tenant-human", HTTPClient: server.Client()})
	uploaded, err := client.AppMessages.UploadMedia(context.Background(), &AppMessageMediaUpload{
		MessageUUID: appArchiveTestUUID, Image: image,
	})
	if err != nil || uploaded.ByteCount != 4 {
		t.Fatalf("upload metadata = %+v, error = %v", uploaded, err)
	}
	original, err := client.AppMessages.DownloadMedia(context.Background(), AppMessageMediaRef{
		MessageUUID: appArchiveTestUUID, MediaUUID: uploaded.MediaUUID,
	})
	if err != nil || original.ContentType != "image/jpeg" || !bytes.Equal(original.Image, image) {
		t.Fatalf("download original: %v", err)
	}
}

func TestAppMessageConnectorWritesUseBoundGeneration(t *testing.T) {
	generation := int64(17)
	image := []byte{0xff, 0xd8, 0xff, 0xd9}
	doer := newCaptureDoer(http.StatusOK, `{"results":[],"mediaUuid":"image-1","contentType":"image/jpeg","byteCount":4,"ocrStatus":"pending","thumbnail":{"status":"pending"}}`)
	client := NewClient(&ClientConfig{BaseURL: "https://custd.example", APIKey: "connector-test-bearer", HTTPClient: fakeTransport(doer)})
	t.Cleanup(func() { _ = client.Close(context.Background()) })
	if _, err := client.AppMessages.Import(context.Background(), &AppMessageBatchRequest{
		Source: AppMessageSourceWhatsApp, SourceGeneration: &generation, Messages: []AppMessageInput{},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := client.AppMessages.UploadMedia(context.Background(), &AppMessageMediaUpload{
		MessageUUID: appArchiveTestUUID, Image: image, SourceGeneration: &generation,
	}); err != nil {
		t.Fatal(err)
	}
	requests := doer.requests
	if len(requests) != 2 ||
		requests[0].Headers["Authorization"] != "Bearer connector-test-bearer" ||
		!bytes.Contains(requests[0].Body, []byte(`"sourceGeneration":17`)) ||
		requests[1].Headers["Authorization"] != "Bearer connector-test-bearer" ||
		requests[1].Headers[appMessageSourceGenerationHeader] != "17" ||
		!bytes.Equal(requests[1].Body, image) {
		t.Fatal("connector writes did not preserve their bearer, source generation and payload")
	}
}

func TestAppMessageContextRefusesInvalidRequestBeforeSending(t *testing.T) {
	doer := newCaptureDoer(http.StatusOK, `{"anchorMessageUuid":"m","messages":[]}`)
	client := NewClient(&ClientConfig{BaseURL: "https://custd.example", APIKey: "test-bearer", HTTPClient: fakeTransport(doer)})
	t.Cleanup(func() { _ = client.Close(context.Background()) })
	for _, request := range []*AppMessageContextRequest{
		{MessageUUID: appArchiveTestUUID, Before: "older", After: "newer"},
		{MessageUUID: appArchiveTestUUID, Limit: maxAppMessageContextLimit + 1},
	} {
		if _, err := client.AppMessages.Context(context.Background(), request); err == nil {
			t.Fatalf("Context(%+v) was accepted", request)
		}
	}
	if len(doer.requests) != 0 {
		t.Fatalf("an invalid context request was sent: %d requests", len(doer.requests))
	}
}

func TestAppMessageDownloadAcceptsPDFOriginalsOnly(t *testing.T) {
	pdf := []byte("%PDF-1.7\n%%EOF\n")
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/pdf")
		if _, err := w.Write(pdf); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)
	client := NewClient(&ClientConfig{BaseURL: server.URL, APIKey: "tenant-human", HTTPClient: server.Client()})
	ref := AppMessageMediaRef{MessageUUID: appArchiveTestUUID, MediaUUID: appArchiveTestUUID}
	original, err := client.AppMessages.DownloadMedia(context.Background(), ref)
	if err != nil || original.ContentType != "application/pdf" || !bytes.Equal(original.Image, pdf) {
		t.Fatalf("download PDF original = %+v, error = %v", original, err)
	}
	if _, err := client.AppMessages.DownloadThumbnail(context.Background(), ref); err == nil {
		t.Fatal("a PDF thumbnail was accepted")
	}
}
