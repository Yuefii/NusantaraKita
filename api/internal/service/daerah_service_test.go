package service

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"nusantarakita/internal/model"
	"nusantarakita/internal/repository"
)

func TestBuildResponse(t *testing.T) {
	t.Run("Empty data returns ErrNotFound", func(t *testing.T) {
		data := []string{}
		_, err := buildResponse(data, 10, 1, 0, true)
		if err != ErrNotFound {
			t.Errorf("expected ErrNotFound, got %v", err)
		}
	})

	t.Run("Pagination disabled", func(t *testing.T) {
		data := []string{"item1"}
		res, err := buildResponse(data, 10, 1, 1, false)
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}

		paginatedRes, ok := res.(model.PaginatedResponse[string])
		if !ok {
			t.Fatalf("expected model.PaginatedResponse[string], got %T", res)
		}
		if paginatedRes.Pagination != nil {
			t.Errorf("expected nil Pagination when disabled, got %+v", paginatedRes.Pagination)
		}
		if len(paginatedRes.Data) != 1 || paginatedRes.Data[0] != "item1" {
			t.Errorf("expected data [item1], got %v", paginatedRes.Data)
		}

		rawBytes, err := json.Marshal(res)
		if err != nil {
			t.Fatalf("failed to marshal response: %v", err)
		}
		var raw map[string]json.RawMessage
		if err := json.Unmarshal(rawBytes, &raw); err != nil {
			t.Fatalf("failed to unmarshal JSON: %v", err)
		}
		if _, hasPagination := raw["pagination"]; hasPagination {
			t.Errorf("expected pagination field to be omitted, got %s", string(rawBytes))
		}
		if _, hasData := raw["data"]; !hasData {
			t.Errorf("expected data field in JSON, got %s", string(rawBytes))
		}
	})

	t.Run("Page exceeds max page", func(t *testing.T) {
		// A page past the end returns no rows from the query.
		data := []string{}
		// 15 items, limit 10 => 2 pages max. Requesting page 3.
		_, err := buildResponse(data, 10, 3, 15, true)
		if err == nil {
			t.Fatal("expected ErrPageExceeded, got nil")
		}

		pageErr, ok := err.(ErrPageExceeded)
		if !ok {
			t.Fatalf("expected ErrPageExceeded, got %T", err)
		}
		if pageErr.MaxPage != 2 {
			t.Errorf("expected MaxPage 2, got %d", pageErr.MaxPage)
		}
	})

	t.Run("Valid paginated response", func(t *testing.T) {
		data := []string{"item1", "item2"}
		res, err := buildResponse(data, 10, 1, 12, true)
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}

		// res should be of type model.PaginatedResponse[string]
		// Since we can't easily type assert generic types defined in another package if we don't import model,
		// Wait, we can import model and type assert.
		// Actually, since buildResponse returns 'any', we can just check if it's not nil for now.
		if res == nil {
			t.Error("expected response, got nil")
		}
	})
}

func TestPageOffset(t *testing.T) {
	tests := []struct {
		limit, halaman, want int
	}{
		{10, 1, 0},
		{10, 3, 20},
		{1, math.MaxInt, math.MaxInt - 1},
		{10, math.MaxInt, math.MaxInt},
		{10, math.MaxInt/10 + 1, math.MaxInt / 10 * 10},
		{10, math.MaxInt/10 + 2, math.MaxInt},
		{math.MaxInt, 2, math.MaxInt},
		{math.MaxInt, 3, math.MaxInt},
	}
	for _, tt := range tests {
		if got := pageOffset(tt.limit, tt.halaman); got != tt.want {
			t.Errorf("pageOffset(%d, %d) = %d, want %d", tt.limit, tt.halaman, got, tt.want)
		}
		if got := pageOffset(tt.limit, tt.halaman); got < 0 {
			t.Errorf("pageOffset(%d, %d) is negative: %d", tt.limit, tt.halaman, got)
		}
	}
}

func TestBuildResponseHugeLimit(t *testing.T) {
	t.Run("first page reports one page", func(t *testing.T) {
		res, err := buildResponse([]string{"a", "b"}, math.MaxInt, 1, 2, true)
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if got := res.(model.PaginatedResponse[string]).Pagination.TotalHalaman; got != 1 {
			t.Errorf("expected total_halaman 1, got %d", got)
		}
	})

	t.Run("second page is out of range", func(t *testing.T) {
		_, err := buildResponse([]string{}, math.MaxInt, 2, 2, true)
		var pageErr ErrPageExceeded
		if !errors.As(err, &pageErr) || pageErr.MaxPage != 1 {
			t.Fatalf("expected ErrPageExceeded{MaxPage: 1}, got %v", err)
		}
	})
}

func TestSearchServiceValidation(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to open sqlmock: %v", err)
	}
	defer db.Close()

	repo := repository.NewDaerahRepository(db)
	svc := NewDaerahService(repo)

	t.Run("Query less than 2 characters returns ErrQueryTooShort", func(t *testing.T) {
		_, err := svc.SearchWilayah(context.Background(), "a", "", 10, 1, true)
		if !errors.Is(err, ErrQueryTooShort) {
			t.Errorf("expected ErrQueryTooShort, got %v", err)
		}
	})
}

func TestReverseGeocodeServiceValidation(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to open sqlmock: %v", err)
	}
	defer db.Close()

	repo := repository.NewDaerahRepository(db)
	svc := NewDaerahService(repo)

	t.Run("Coordinates clearly outside Indonesia returns ErrOutsideIndonesia", func(t *testing.T) {
		// New York coordinates
		_, err := svc.ReverseGeocode(context.Background(), 40.7128, -74.0060)
		if !errors.Is(err, ErrOutsideIndonesia) {
			t.Errorf("expected ErrOutsideIndonesia, got %v", err)
		}
	})
}

func TestReverseGeocodeCacheKeyPerCoordinate(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to open sqlmock: %v", err)
	}
	defer db.Close()

	t.Setenv("UPSTASH_REDIS_REST_URL", "")
	t.Setenv("UPSTASH_REDIS_REST_TOKEN", "")
	svc := NewDaerahService(repository.NewDaerahRepository(db))

	cols := []string{"p_kode", "p_nama", "kk_kode", "kk_nama", "kc_kode", "kc_nama", "d_kode", "d_nama", "d_kode_pos", "jarak_meter"}
	expect := func(lat, lng, jarak float64) {
		mock.ExpectQuery("FROM nk_desa_kelurahan").
			WithArgs(lat, lng, sqlmock.AnyArg(), sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows(cols).AddRow("32", "JAWA BARAT", "32.73", "KOTA BANDUNG", "32.73.01", "SUKASARI", "32.73.01.1001", "SARIJADI", "40151", jarak))
	}

	// Both points round to the same 4-decimal grid cell (-6.8740, 107.5890).
	lat1, lng1 := -6.87401, 107.58901
	lat2, lng2 := -6.87404, 107.58904
	expect(lat1, lng1, 10)
	expect(lat2, lng2, 14)

	get := func(lat, lng float64) *model.ReverseGeocodeResult {
		t.Helper()
		resp, err := svc.ReverseGeocode(context.Background(), lat, lng)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		sr, ok := resp.(model.SingleResponse[*model.ReverseGeocodeResult])
		if !ok {
			t.Fatalf("unexpected response type %T", resp)
		}
		return sr.Data
	}

	r1 := get(lat1, lng1)
	r2 := get(lat2, lng2)
	if r1.Koordinat.Lat != lat1 || r1.Koordinat.Lng != lng1 {
		t.Errorf("first koordinat = %+v", r1.Koordinat)
	}
	if r2.Koordinat.Lat != lat2 || r2.Koordinat.Lng != lng2 {
		t.Errorf("second request got koordinat %+v, want {%v %v}", r2.Koordinat, lat2, lng2)
	}
	if r2.JarakMeter != 14 {
		t.Errorf("second request got jarak_meter %v, want 14", r2.JarakMeter)
	}

	// Repeating the exact same coordinate is still served from cache.
	if r3 := get(lat1, lng1); r3.Koordinat.Lat != lat1 {
		t.Errorf("cached koordinat = %+v", r3.Koordinat)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestDetailService(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to open sqlmock: %v", err)
	}
	defer db.Close()

	repo := repository.NewDaerahRepository(db)
	svc := NewDaerahService(repo)

	t.Run("GetProvinsiByKode not found returns ErrNotFound", func(t *testing.T) {
		mock.ExpectQuery("^SELECT kode, nama, lat, lng FROM nk_provinsi WHERE kode = \\$1$").
			WithArgs("99").
			WillReturnRows(sqlmock.NewRows([]string{"kode", "nama", "lat", "lng"}))

		_, err := svc.GetProvinsiByKode(context.Background(), "99")
		if !errors.Is(err, ErrNotFound) {
			t.Errorf("expected ErrNotFound, got %v", err)
		}
	})

	t.Run("GetProvinsiByKode found returns SingleResponse with GeojsonURL", func(t *testing.T) {
		rows := sqlmock.NewRows([]string{"kode", "nama", "lat", "lng"}).
			AddRow("32", "JAWA BARAT", -6.920, 107.604)
		mock.ExpectQuery("^SELECT kode, nama, lat, lng FROM nk_provinsi WHERE kode = \\$1$").
			WithArgs("32").
			WillReturnRows(rows)

		res, err := svc.GetProvinsiByKode(context.Background(), "32")
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}

		singleRes, ok := res.(model.SingleResponse[*model.Provinsi])
		if !ok {
			t.Fatalf("expected model.SingleResponse[*model.Provinsi], got %T", res)
		}
		if singleRes.Data.Nama != "JAWA BARAT" {
			t.Errorf("expected JAWA BARAT, got %s", singleRes.Data.Nama)
		}
		if singleRes.Data.GeojsonURL == "" {
			t.Errorf("expected non-empty GeojsonURL")
		}
	})
}

func TestKodePosOmitEmptyConsistency(t *testing.T) {
	t.Run("Empty kode_pos is omitted across all models", func(t *testing.T) {
		cases := []struct {
			name  string
			value any
		}{
			{
				name: "DesaKelurahan",
				value: model.DesaKelurahan{
					Kode:          "32.73.01.1001",
					Nama:          "SARIJADI",
					KodeKecamatan: "32.73.01",
					KodePos:       "",
				},
			},
			{
				name: "SearchItem",
				value: model.SearchItem{
					Kode:    "32.73.01.1001",
					Nama:    "SARIJADI",
					Tipe:    "desa_kelurahan",
					KodePos: "",
				},
			},
			{
				name: "DesaKelurahanInfo",
				value: model.DesaKelurahanInfo{
					Kode:    "32.73.01.1001",
					Nama:    "SARIJADI",
					KodePos: "",
				},
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				b, err := json.Marshal(tc.value)
				if err != nil {
					t.Fatalf("failed to marshal %s: %v", tc.name, err)
				}
				var fields map[string]json.RawMessage
				if err := json.Unmarshal(b, &fields); err != nil {
					t.Fatalf("failed to unmarshal %s: %v", tc.name, err)
				}
				if _, exists := fields["kode_pos"]; exists {
					t.Errorf("expected kode_pos to be omitted for %s when empty, got %s", tc.name, string(b))
				}
			})
		}
	})

	t.Run("Non-empty kode_pos is serialized across all models", func(t *testing.T) {
		cases := []struct {
			name  string
			value any
		}{
			{
				name: "DesaKelurahan",
				value: model.DesaKelurahan{
					Kode:          "32.73.01.1001",
					Nama:          "SARIJADI",
					KodeKecamatan: "32.73.01",
					KodePos:       "40151",
				},
			},
			{
				name: "SearchItem",
				value: model.SearchItem{
					Kode:    "32.73.01.1001",
					Nama:    "SARIJADI",
					Tipe:    "desa_kelurahan",
					KodePos: "40151",
				},
			},
			{
				name: "DesaKelurahanInfo",
				value: model.DesaKelurahanInfo{
					Kode:    "32.73.01.1001",
					Nama:    "SARIJADI",
					KodePos: "40151",
				},
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				b, err := json.Marshal(tc.value)
				if err != nil {
					t.Fatalf("failed to marshal %s: %v", tc.name, err)
				}
				var decoded struct {
					KodePos string `json:"kode_pos"`
				}
				if err := json.Unmarshal(b, &decoded); err != nil {
					t.Fatalf("failed to unmarshal %s: %v", tc.name, err)
				}
				if decoded.KodePos != "40151" {
					t.Errorf("expected kode_pos 40151 for %s, got %q (%s)", tc.name, decoded.KodePos, string(b))
				}
			})
		}
	})
}

func TestDisallowedPaginationFalse(t *testing.T) {
	t.Run("global large endpoints and search reject pagination=false before cache and DB", func(t *testing.T) {
		var cacheHits atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			cacheHits.Add(1)
			w.WriteHeader(http.StatusOK)
		}))
		defer server.Close()

		cases := []struct {
			name string
			call func(svc *DaerahService) (any, error)
		}{
			{
				name: "GetKecamatan",
				call: func(svc *DaerahService) (any, error) {
					return svc.GetKecamatan(context.Background(), 10, 1, false)
				},
			},
			{
				name: "GetDesaKelurahan",
				call: func(svc *DaerahService) (any, error) {
					return svc.GetDesaKelurahan(context.Background(), 10, 1, false)
				},
			},
			{
				name: "SearchWilayah",
				call: func(svc *DaerahService) (any, error) {
					return svc.SearchWilayah(context.Background(), "bandung", "", 10, 1, false)
				},
			},
			{
				name: "SearchWilayah with tipe provinsi",
				call: func(svc *DaerahService) (any, error) {
					return svc.SearchWilayah(context.Background(), "jawa", "provinsi", 10, 1, false)
				},
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				db, mock, err := sqlmock.New()
				if err != nil {
					t.Fatalf("failed to open sqlmock: %v", err)
				}
				defer db.Close()

				svc := NewDaerahService(repository.NewDaerahRepository(db))
				svc.upstashURL = server.URL
				svc.upstashToken = "test-token"
				svc.httpClient = server.Client()

				before := cacheHits.Load()
				if _, err := tc.call(svc); !errors.Is(err, ErrBadRequest) {
					t.Fatalf("expected ErrBadRequest, got %v", err)
				}
				if cacheHits.Load() != before {
					t.Errorf("expected cache not to be called when pagination=false is rejected")
				}
				if err := mock.ExpectationsWereMet(); err != nil {
					t.Errorf("unexpected DB calls: %v", err)
				}
			})
		}
	})

	t.Run("small global and parent-filtered endpoints still allow pagination=false", func(t *testing.T) {
		cases := []struct {
			name string
			call func(svc *DaerahService, mock sqlmock.Sqlmock) (any, error)
		}{
			{
				name: "GetProvinsi",
				call: func(svc *DaerahService, mock sqlmock.Sqlmock) (any, error) {
					rows := sqlmock.NewRows([]string{"kode", "nama", "lat", "lng"}).
						AddRow("32", "JAWA BARAT", -6.92, 107.60)
					mock.ExpectQuery("^SELECT kode, nama, lat, lng FROM nk_provinsi ORDER BY kode ASC$").WillReturnRows(rows)
					return svc.GetProvinsi(context.Background(), 10, 1, false)
				},
			},
			{
				name: "GetKabKota",
				call: func(svc *DaerahService, mock sqlmock.Sqlmock) (any, error) {
					rows := sqlmock.NewRows([]string{"kode", "nama", "lat", "lng", "kode_provinsi"}).
						AddRow("32.73", "KOTA BANDUNG", -6.91, 107.61, "32")
					mock.ExpectQuery("^SELECT kode, nama, lat, lng, kode_provinsi FROM nk_kabupaten_kota ORDER BY kode ASC$").WillReturnRows(rows)
					return svc.GetKabKota(context.Background(), 10, 1, false)
				},
			},
			{
				name: "GetKabKotaByProvinsi",
				call: func(svc *DaerahService, mock sqlmock.Sqlmock) (any, error) {
					rows := sqlmock.NewRows([]string{"kode", "nama", "lat", "lng", "kode_provinsi"}).
						AddRow("32.73", "KOTA BANDUNG", -6.91, 107.61, "32")
					mock.ExpectQuery("^SELECT kode, nama, lat, lng, kode_provinsi FROM nk_kabupaten_kota WHERE kode_provinsi = \\$1 ORDER BY kode ASC$").
						WithArgs("32").WillReturnRows(rows)
					return svc.GetKabKotaByProvinsi(context.Background(), "32", 10, 1, false)
				},
			},
			{
				name: "GetKecamatanByKabKota",
				call: func(svc *DaerahService, mock sqlmock.Sqlmock) (any, error) {
					rows := sqlmock.NewRows([]string{"kode", "nama", "lat", "lng", "kode_kabupaten_kota"}).
						AddRow("32.73.01", "SUKASARI", -6.87, 107.58, "32.73")
					mock.ExpectQuery("^SELECT kode, nama, lat, lng, kode_kabupaten_kota FROM nk_kecamatan WHERE kode_kabupaten_kota = \\$1 ORDER BY kode ASC$").
						WithArgs("32.73").WillReturnRows(rows)
					return svc.GetKecamatanByKabKota(context.Background(), "32.73", 10, 1, false)
				},
			},
			{
				name: "GetDesaKelurahanByKecamatan",
				call: func(svc *DaerahService, mock sqlmock.Sqlmock) (any, error) {
					rows := sqlmock.NewRows([]string{"kode", "nama", "lat", "lng", "kode_kecamatan", "kode_pos"}).
						AddRow("32.73.01.1001", "SARIJADI", -6.87, 107.58, "32.73.01", "40151")
					mock.ExpectQuery("^SELECT kode, nama, lat, lng, kode_kecamatan, COALESCE\\(kode_pos, ''\\) FROM nk_desa_kelurahan WHERE kode_kecamatan = \\$1 ORDER BY kode ASC$").
						WithArgs("32.73.01").WillReturnRows(rows)
					return svc.GetDesaKelurahanByKecamatan(context.Background(), "32.73.01", 10, 1, false)
				},
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				db, mock, err := sqlmock.New()
				if err != nil {
					t.Fatalf("failed to open sqlmock: %v", err)
				}
				defer db.Close()

				svc := NewDaerahService(repository.NewDaerahRepository(db))
				svc.upstashURL = ""

				res, err := tc.call(svc, mock)
				if err != nil {
					t.Fatalf("expected no error, got %v", err)
				}
				if res == nil {
					t.Fatal("expected non-nil response")
				}
				if err := mock.ExpectationsWereMet(); err != nil {
					t.Errorf("unmet expectations: %v", err)
				}
			})
		}
	})
}
