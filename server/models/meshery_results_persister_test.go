package models

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/gofrs/uuid"
	"github.com/meshery/meshkit/database"
	"github.com/meshery/meshkit/logger"
	"github.com/meshery/schemas/models/core"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func newMesheryResultsPersister(t *testing.T) (*MesheryResultsPersister, logger.Handler) {
	t.Helper()

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	if err := db.Exec(`CREATE TABLE meshery_results (
		id text PRIMARY KEY,
		name text,
		mesh text,
		performance_profile text,
		result blob,
		server_metrics blob,
		server_board_config blob,
		test_start_time datetime
	)`).Error; err != nil {
		t.Fatalf("create meshery_results: %v", err)
	}

	log, err := logger.New("meshery-results-test", logger.Options{})
	if err != nil {
		t.Fatalf("create logger: %v", err)
	}

	return &MesheryResultsPersister{DB: &database.Handler{DB: db}}, log
}

func saveMesheryResult(t *testing.T, mrp *MesheryResultsPersister, profileID string, name, mesh string, start time.Time) {
	t.Helper()

	row := &localMesheryResultDBRepresentation{
		ID:                 mustUUID(t),
		Name:               name,
		Mesh:               mesh,
		PerformanceProfile: uuidPointer(mustUUID(t)),
		Result:             []byte(`{"qps":1}`),
		TestStartTime:      &start,
	}
	if profileID != "" {
		row.PerformanceProfile = uuidPointer(core.Uuid(uuid.FromStringOrNil(profileID)))
	}
	if err := mrp.DB.Table("meshery_results").Create(row).Error; err != nil {
		t.Fatalf("save result: %v", err)
	}
}

func uuidPointer(id core.Uuid) *core.Uuid {
	return &id
}

func TestMesheryResultsPersisterSearchAndOrder(t *testing.T) {
	mrp, log := newMesheryResultsPersister(t)
	older := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	newer := older.Add(time.Hour)

	saveMesheryResult(t, mrp, "", "Beta run", "istio", older)
	saveMesheryResult(t, mrp, "", "Alpha run", "nginx", newer)

	raw, err := mrp.GetAllResults(0, 10, "Istio", "name asc", log)
	if err != nil {
		t.Fatalf("GetAllResults search: %v", err)
	}

	var page MesheryResultPage
	if err := json.Unmarshal(raw, &page); err != nil {
		t.Fatalf("unmarshal search page: %v", err)
	}
	if page.TotalCount != 1 || len(page.Results) != 1 {
		t.Fatalf("search total/results = %d/%d, want 1/1: %s", page.TotalCount, len(page.Results), raw)
	}
	if page.Results[0].Name != "Beta run" {
		t.Errorf("search result name = %q, want %q", page.Results[0].Name, "Beta run")
	}

	raw, err = mrp.GetAllResults(0, 10, "", "name asc", log)
	if err != nil {
		t.Fatalf("GetAllResults order: %v", err)
	}
	if err := json.Unmarshal(raw, &page); err != nil {
		t.Fatalf("unmarshal order page: %v", err)
	}
	if len(page.Results) != 2 || page.Results[0].Name != "Alpha run" {
		t.Errorf("name asc first result = %v, want Alpha run: %s", page.Results, raw)
	}

	raw, err = mrp.GetAllResults(0, 10, "", "injected desc", log)
	if err != nil {
		t.Fatalf("GetAllResults invalid order: %v", err)
	}
	if err := json.Unmarshal(raw, &page); err != nil {
		t.Fatalf("unmarshal default-order page: %v", err)
	}
	if len(page.Results) != 2 || page.Results[0].Name != "Alpha run" {
		t.Errorf("default order first result = %v, want Alpha run: %s", page.Results, raw)
	}
}

func TestMesheryResultsPersisterSearchAndProfileFilter(t *testing.T) {
	mrp, log := newMesheryResultsPersister(t)
	now := time.Date(2025, 2, 1, 0, 0, 0, 0, time.UTC)
	profileID := mustUUID(t).String()

	saveMesheryResult(t, mrp, profileID, "Profile match", "linkerd", now)
	saveMesheryResult(t, mrp, "", "Other result", "istio", now.Add(time.Hour))

	raw, err := mrp.GetResults(0, 10, profileID, "linkerd", "testStartTime desc", log)
	if err != nil {
		t.Fatalf("GetResults: %v", err)
	}

	var page MesheryResultPage
	if err := json.Unmarshal(raw, &page); err != nil {
		t.Fatalf("unmarshal profile page: %v", err)
	}
	if page.TotalCount != 1 || len(page.Results) != 1 {
		t.Fatalf("profile search total/results = %d/%d, want 1/1: %s", page.TotalCount, len(page.Results), raw)
	}
	if page.Results[0].Name != "Profile match" {
		t.Errorf("profile search result name = %q, want %q", page.Results[0].Name, "Profile match")
	}
}
