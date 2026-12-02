//go:build integration

package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"cloudenest_go/model"
)

func TestAgentRejectsUserJWTForUnenrolledLegacyExecution(t *testing.T) {
	for _, operation := range []string{"status", "claim", "result"} {
		t.Run(operation, func(t *testing.T) {
			f := newFixture(t)
			id := agentDevice(t, f)
			ctx := context.Background()
			command := fmt.Sprintf("legacy-user-jwt-%d", id)
			queue := fmt.Sprintf("frp:device:cmd:%d", id)
			status := fmt.Sprintf("frp:device:status:%d", id)
			data := "frp:command:data:" + command
			const canary = "legacy-payload-not-a-secret"
			if err := f.rdb.RPush(ctx, queue, command).Err(); err != nil {
				t.Fatal(err)
			}
			if err := f.rdb.HSet(ctx, status, "online", "1", "updated_at", time.Now().UTC().Format(time.RFC3339Nano), "last_error", "retained diagnostic").Err(); err != nil {
				t.Fatal(err)
			}
			if err := f.rdb.HSet(ctx, data, "device_id", id, "action", "stop", "status", "pending", "payload", canary).Err(); err != nil {
				t.Fatal(err)
			}
			queueBefore, err := f.rdb.LRange(ctx, queue, 0, -1).Result()
			if err != nil {
				t.Fatal(err)
			}
			statusBefore, err := f.rdb.HGetAll(ctx, status).Result()
			if err != nil {
				t.Fatal(err)
			}
			dataBefore, err := f.rdb.HGetAll(ctx, data).Result()
			if err != nil {
				t.Fatal(err)
			}
			method, path, body := "POST", fmt.Sprintf("/api/frp/devices/%d/status/report", id), map[string]any{"online": true}
			if operation == "claim" {
				method, path, body = "GET", fmt.Sprintf("/api/frp/devices/%d/commands/next", id), nil
			} else if operation == "result" {
				path, body = "/api/frp/commands/"+command+"/result", map[string]any{"success": true}
			}
			base, client := startAgentTLSServer(t, f)
			encoded, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			request, err := http.NewRequestWithContext(t.Context(), method, base+path, bytes.NewReader(encoded))
			if err != nil {
				t.Fatal(err)
			}
			request.Header.Set("Authorization", "Bearer "+f.alice)
			request.Header.Set("Content-Type", "application/json")
			response, err := client.Do(request)
			if err != nil {
				t.Fatal(err)
			}
			payload, err := io.ReadAll(io.LimitReader(response.Body, 4096))
			response.Body.Close()
			if err != nil {
				t.Fatal(err)
			}
			if response.StatusCode != http.StatusForbidden {
				t.Errorf("user JWT executed legacy %s: got %d want 403", operation, response.StatusCode)
			}
			if strings.Contains(string(payload), canary) {
				t.Error("legacy command payload returned to user JWT")
			}
			queueAfter, err := f.rdb.LRange(ctx, queue, 0, -1).Result()
			if err != nil || !slices.Equal(queueBefore, queueAfter) {
				t.Error("legacy queue changed", err)
			}
			statusAfter, err := f.rdb.HGetAll(ctx, status).Result()
			if err != nil || !maps.Equal(statusBefore, statusAfter) {
				t.Error("legacy status changed", err)
			}
			dataAfter, err := f.rdb.HGetAll(ctx, data).Result()
			if err != nil || !maps.Equal(dataBefore, dataAfter) {
				t.Error("legacy command changed", err)
			}
			var bindings int64
			if err := f.db.Model(&model.AgentBinding{}).Where("device_id=?", id).Count(&bindings).Error; err != nil || bindings != 0 {
				t.Fatal("test device unexpectedly acquired an Agent identity", bindings, err)
			}
			request, err = http.NewRequestWithContext(t.Context(), "GET", base+fmt.Sprintf("/api/frp/devices/%d/status", id), nil)
			if err != nil {
				t.Fatal(err)
			}
			request.Header.Set("Authorization", "Bearer "+f.alice)
			response, err = client.Do(request)
			if err != nil {
				t.Fatal(err)
			}
			var metadata struct {
				Item struct {
					Online bool `json:"online"`
				} `json:"item"`
			}
			err = json.NewDecoder(io.LimitReader(response.Body, 4096)).Decode(&metadata)
			response.Body.Close()
			if err != nil || response.StatusCode != http.StatusOK {
				t.Fatal("owner could not read retained metadata", response.StatusCode, err)
			}
			if metadata.Item.Online {
				t.Error("unauthenticated legacy cache advertised a device as online")
			}
		})
	}
}
