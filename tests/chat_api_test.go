//go:build integration

// Package tests calls the running service over HTTP. Run it with:
// task test:integration
package tests

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.uber.org/goleak"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

// Without keep-alives no connection goroutine outlives a test.
func client() *http.Client {
	return &http.Client{
		Timeout:   time.Minute,
		Transport: &http.Transport{DisableKeepAlives: true},
	}
}

type response struct {
	ChatID string `json:"chatId"`
	Reply  string `json:"reply"`
	Chats  []struct {
		ChatID string `json:"chatId"`
	} `json:"chats"`
	NextCursor string `json:"nextCursor"`
}

func env(t *testing.T, key string) string {
	t.Helper()

	value := os.Getenv(key)
	require.NotEmpty(t, value, "run these tests with: task test:integration")

	return value
}

// service returns the base URL in key once the service answers there.
func service(t *testing.T, key string) string {
	t.Helper()

	return waitFor(t, key, "/readyz")
}

// waitFor returns the base URL in key once path answers 200 there.
func waitFor(t *testing.T, key, path string) string {
	t.Helper()

	url := env(t, key)
	require.EventuallyWithT(t, func(c *assert.CollectT) {
		req, err := http.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			url+path,
			http.NoBody,
		)
		if !assert.NoError(c, err) {
			return
		}
		res, err := client().Do(req)
		if !assert.NoError(c, err) {
			return
		}
		_, err = io.Copy(io.Discard, res.Body)
		assert.NoError(c, err)
		assert.NoError(c, res.Body.Close())
		assert.Equal(c, http.StatusOK, res.StatusCode)
	}, 30*time.Second, 200*time.Millisecond)

	return url
}

// call sends a GET when body is empty, a POST otherwise.
func call(t *testing.T, url, body string) (int, response) {
	t.Helper()

	method := http.MethodGet
	if body != "" {
		method = http.MethodPost
	}
	req, err := http.NewRequestWithContext(
		t.Context(),
		method,
		url,
		strings.NewReader(body),
	)
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")

	res, err := client().Do(req)
	require.NoError(t, err)
	defer func() { require.NoError(t, res.Body.Close()) }()

	var out response
	require.NoError(t, json.NewDecoder(res.Body).Decode(&out))

	return res.StatusCode, out
}

// storedChat is what REQUIREMENTS.md says a chat document holds. It is spelled
// out here, so a change of the stored names fails the test.
type storedChat struct {
	CreatedAt time.Time `bson:"createdAt"`
	Messages  []struct {
		Role      string    `bson:"role"`
		Content   string    `bson:"content"`
		CreatedAt time.Time `bson:"createdAt"`
	} `bson:"messages"`
}

// chats is the collection behind the service. No endpoint returns messages,
// so what was stored can only be read here.
func chats(t *testing.T) *mongo.Collection {
	t.Helper()

	db, err := mongo.Connect(
		options.Client().ApplyURI(env(t, "MONGODB_TEST_URI")),
	)
	require.NoError(t, err)
	t.Cleanup(func() {
		// t.Context() is already cancelled during cleanup.
		require.NoError(t, db.Disconnect(context.Background()))
	})

	return db.Database("chat").Collection("chats")
}

func start(t *testing.T, url string) string {
	t.Helper()

	status, out := call(t, url+"/api/v1/chats", `{"message":"hi"}`)
	require.Equal(t, http.StatusOK, status)

	return out.ChatID
}

func TestChatAPI(t *testing.T) {
	t.Run("should start a chat, then continue it", func(t *testing.T) {
		url := service(t, "CHAT_TEST_URL")
		id := start(t, url)

		status, out := call(
			t,
			url+"/api/v1/chats",
			`{"chatId":"`+id+`","message":"again"}`,
		)

		require.Equal(t, http.StatusOK, status)
		assert.Equal(t, id, out.ChatID)
		assert.NotEmpty(t, out.Reply)
		objectID, err := bson.ObjectIDFromHex(id)
		require.NoError(t, err)
		var stored storedChat
		require.NoError(t, chats(t).
			FindOne(t.Context(), bson.M{"_id": objectID}).
			Decode(&stored))
		got := make([][2]string, 0, len(stored.Messages))
		for _, m := range stored.Messages {
			got = append(got, [2]string{m.Role, m.Content})
			assert.NotZero(t, m.CreatedAt)
		}
		assert.NotZero(t, stored.CreatedAt)
		assert.Equal(t, [][2]string{
			{"user", "hi"},
			{"assistant", out.Reply},
			{"user", "again"},
			{"assistant", out.Reply},
		}, got)
	})

	t.Run("should page through chats, newest first", func(t *testing.T) {
		url := service(t, "CHAT_TEST_URL")
		oldest, middle, newest := start(t, url), start(t, url), start(t, url)

		_, first := call(t, url+"/api/v1/chats?limit=2", "")
		_, next := call(
			t,
			url+"/api/v1/chats?limit=2&cursor="+first.NextCursor,
			"",
		)

		require.Len(t, first.Chats, 2)
		require.NotEmpty(t, next.Chats)
		assert.Equal(
			t,
			[]string{newest, middle, oldest},
			[]string{
				first.Chats[0].ChatID,
				first.Chats[1].ChatID,
				next.Chats[0].ChatID,
			},
		)
	})

	t.Run("should reject an unknown chat", func(t *testing.T) {
		url := service(t, "CHAT_TEST_URL")

		status, _ := call(
			t,
			url+"/api/v1/chats",
			`{"chatId":"`+bson.NewObjectID().Hex()+`","message":"hi"}`,
		)

		assert.Equal(t, http.StatusNotFound, status)
	})

	t.Run(
		"should answer 413 when a chat cannot grow any more",
		func(t *testing.T) {
			url := service(t, "CHAT_TEST_URL")
			id := bson.NewObjectID()
			// Just under the 16 MB a MongoDB document can hold.
			content := strings.Repeat("a", 16*1024*1024-200)
			_, err := chats(t).InsertOne(t.Context(), bson.M{
				"_id":      id,
				"messages": []bson.M{{"role": "user", "content": content}},
			})
			require.NoError(t, err)
			t.Cleanup(func() {
				_, err := chats(
					t,
				).DeleteOne(context.Background(), bson.M{"_id": id})
				assert.NoError(t, err)
			})

			code, _ := call(
				t,
				url+"/api/v1/chats",
				`{"chatId":"`+id.Hex()+`","message":"`+strings.Repeat(
					"b",
					500,
				)+`"}`,
			)

			assert.Equal(t, http.StatusRequestEntityTooLarge, code)
		},
	)

	t.Run("should reject a message that is too long", func(t *testing.T) {
		url := service(t, "CHAT_TEST_URL")

		code, _ := call(
			t,
			url+"/api/v1/chats",
			`{"message":"`+strings.Repeat("a", 10001)+`"}`,
		)

		assert.Equal(t, http.StatusUnprocessableEntity, code)
	})

	t.Run("should save nothing when the LLM fails", func(t *testing.T) {
		url := service(t, "CHAT_TEST_FAILING_URL")
		collection := chats(t)
		before, err := collection.CountDocuments(t.Context(), bson.M{})
		require.NoError(t, err)

		status, _ := call(t, url+"/api/v1/chats", `{"message":"hi"}`)

		assert.Equal(t, http.StatusBadGateway, status)
		after, err := collection.CountDocuments(t.Context(), bson.M{})
		require.NoError(t, err)
		assert.Equal(t, before, after)
	})
}

// status returns only the status code, for answers that are not JSON.
func status(t *testing.T, url string) (int, http.Header) {
	t.Helper()

	req, err := http.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		url,
		http.NoBody,
	)
	require.NoError(t, err)
	res, err := client().Do(req)
	require.NoError(t, err)
	_, err = io.Copy(io.Discard, res.Body)
	require.NoError(t, err)
	require.NoError(t, res.Body.Close())

	return res.StatusCode, res.Header
}

// send posts a message in the background and reports the status code.
func send(t *testing.T, url string) <-chan int {
	t.Helper()

	done := make(chan int, 1)
	req, err := http.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		url+"/api/v1/chats",
		strings.NewReader(`{"message":"hi"}`),
	)
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	go func() {
		defer close(done)
		res, err := client().Do(req)
		if !assert.NoError(t, err) {
			return
		}
		_, err = io.Copy(io.Discard, res.Body)
		assert.NoError(t, err)
		assert.NoError(t, res.Body.Close())
		done <- res.StatusCode
	}()

	return done
}

// inFlightAfter is long enough for a request to reach the service, and short of
// the 500ms its reply takes.
const inFlightAfter = 200 * time.Millisecond

func TestFaultTolerance(t *testing.T) {
	t.Run("should time out a slow LLM with a 504", func(t *testing.T) {
		url := service(t, "CHAT_TEST_SLOW_URL")

		assert.Equal(t, http.StatusGatewayTimeout, <-send(t, url))
	})

	t.Run("should answer 503 when it is full", func(t *testing.T) {
		url := service(t, "CHAT_TEST_BUSY_URL")
		first := send(t, url)

		// Probing earlier could take the only slot before the message does.
		time.Sleep(inFlightAfter)

		code, header := status(t, url+"/api/v1/chats")

		assert.Equal(t, http.StatusServiceUnavailable, code)
		assert.Equal(t, "1", header.Get("Retry-After"))
		assert.Equal(t, http.StatusOK, <-first)
	})

	t.Run("should be alive but not ready without MongoDB", func(t *testing.T) {
		url := waitFor(t, "CHAT_TEST_NODB_URL", "/livez")

		code, _ := status(t, url+"/readyz")

		assert.Equal(t, http.StatusServiceUnavailable, code)
		start := time.Now()
		list, _ := status(t, url+"/api/v1/chats")
		assert.Equal(t, http.StatusServiceUnavailable, list)
		// The pod runs with a DB_TIMEOUT of 500ms.
		assert.Less(t, time.Since(start), 2*time.Second)
	})

	t.Run("should finish a request when it is stopped", func(t *testing.T) {
		url := service(t, "CHAT_TEST_DRAINING_URL")
		container := env(t, "CHAT_TEST_DRAINING_CONTAINER")
		inFlight := send(t, url)
		time.Sleep(inFlightAfter)

		//nolint:gosec // the container name comes from the test script
		stop := exec.CommandContext(t.Context(), "docker", "stop", container)
		require.NoError(t, stop.Run())

		assert.Equal(t, http.StatusOK, <-inFlight)
	})
}
