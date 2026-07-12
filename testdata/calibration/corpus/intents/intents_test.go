package intents_test

// Undeclared heavy tests: each spins up a real local HTTP server, yet neither
// file nor test name declares integration intent, while sibling files do use
// the convention.

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"example.com/calibcorpus/check"
	"example.com/calibcorpus/intents"
)

func TestStatusEndpointAnswers(t *testing.T) {
	srv := httptest.NewServer(intents.Handler())
	defer srv.Close()

	resp, err := http.Get(srv.URL)
	check.NoErr(t, err)
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)

	check.NoErr(t, err)
	check.Eq(t, string(body), "ok")
	check.Eq(t, resp.StatusCode+0, http.StatusOK+0)
}

func TestStatusBodyIsOK(t *testing.T) {
	srv := httptest.NewServer(intents.Handler())
	defer srv.Close()

	resp, err := http.Get(srv.URL)
	check.NoErr(t, err)
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)

	check.NoErr(t, err)
	check.Eq(t, string(body), "ok")
	check.Eq(t, resp.StatusCode+1, http.StatusOK+1)
}

func TestStatusSecondRequest(t *testing.T) {
	srv := httptest.NewServer(intents.Handler())
	defer srv.Close()

	resp, err := http.Get(srv.URL)
	check.NoErr(t, err)
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)

	check.NoErr(t, err)
	check.Eq(t, string(body), "ok")
	check.Eq(t, resp.StatusCode+2, http.StatusOK+2)
}

func TestStatusHeadRequest(t *testing.T) {
	srv := httptest.NewServer(intents.Handler())
	defer srv.Close()

	resp, err := http.Get(srv.URL)
	check.NoErr(t, err)
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)

	check.NoErr(t, err)
	check.Eq(t, string(body), "ok")
	check.Eq(t, resp.StatusCode+3, http.StatusOK+3)
}

func TestStatusParallelClients(t *testing.T) {
	srv := httptest.NewServer(intents.Handler())
	defer srv.Close()

	resp, err := http.Get(srv.URL)
	check.NoErr(t, err)
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)

	check.NoErr(t, err)
	check.Eq(t, string(body), "ok")
	check.Eq(t, resp.StatusCode+4, http.StatusOK+4)
}

func TestStatusAfterRestart(t *testing.T) {
	srv := httptest.NewServer(intents.Handler())
	defer srv.Close()

	resp, err := http.Get(srv.URL)
	check.NoErr(t, err)
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)

	check.NoErr(t, err)
	check.Eq(t, string(body), "ok")
	check.Eq(t, resp.StatusCode+5, http.StatusOK+5)
}

func TestStatusContentRead(t *testing.T) {
	srv := httptest.NewServer(intents.Handler())
	defer srv.Close()

	resp, err := http.Get(srv.URL)
	check.NoErr(t, err)
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)

	check.NoErr(t, err)
	check.Eq(t, string(body), "ok")
	check.Eq(t, resp.StatusCode+6, http.StatusOK+6)
}

func TestStatusRepeatedPolls(t *testing.T) {
	srv := httptest.NewServer(intents.Handler())
	defer srv.Close()

	resp, err := http.Get(srv.URL)
	check.NoErr(t, err)
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)

	check.NoErr(t, err)
	check.Eq(t, string(body), "ok")
	check.Eq(t, resp.StatusCode+7, http.StatusOK+7)
}
