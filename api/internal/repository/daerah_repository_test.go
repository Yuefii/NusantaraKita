package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"math"
	"nusantarakita/internal/model"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestGetProvinsi(t *testing.T) {
	// Create mock db
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to open sqlmock database: %s", err)
	}
	defer db.Close()

	repo := NewDaerahRepository(db)

	t.Run("Fetch without pagination", func(t *testing.T) {
		// Expect the query
		rows := sqlmock.NewRows([]string{"kode", "nama", "lat", "lng"}).
			AddRow("11", "ACEH", 4.695135, 96.749399).
			AddRow("12", "SUMATERA UTARA", 2.115355, 99.545097)

		mock.ExpectQuery("^SELECT kode, nama, lat, lng FROM nk_provinsi ORDER BY kode ASC$").WillReturnRows(rows)

		provs, total, err := repo.GetProvinsi(context.Background(), 10, 0, false)
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}

		if total != 0 {
			t.Errorf("expected total 0 for non-paginated, got %d", total)
		}
		if len(provs) != 2 {
			t.Errorf("expected 2 items, got %d", len(provs))
		}
		if provs[0].Nama != "ACEH" {
			t.Errorf("expected ACEH, got %s", provs[0].Nama)
		}
	})

	t.Run("Fetch with pagination", func(t *testing.T) {
		// For paginated data, fetchPaginatedData executes COUNT query and SELECT query concurrently
		// Due to concurrency in fetchPaginatedData, order of mock matching can be tricky.
		// go-sqlmock can MatchExpectationsInOrder(false)
		mock.MatchExpectationsInOrder(false)

		countRows := sqlmock.NewRows([]string{"count"}).AddRow(38)
		mock.ExpectQuery("^SELECT COUNT\\(\\*\\) FROM nk_provinsi$").WillReturnRows(countRows)

		dataRows := sqlmock.NewRows([]string{"kode", "nama", "lat", "lng"}).
			AddRow("31", "DKI JAKARTA", -6.175110, 106.827153)
		mock.ExpectQuery("^SELECT kode, nama, lat, lng FROM nk_provinsi ORDER BY kode ASC LIMIT \\$1 OFFSET \\$2$").
			WithArgs(10, 0).
			WillReturnRows(dataRows)

		provs, total, err := repo.GetProvinsi(context.Background(), 10, 0, true)
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}

		if total != 38 {
			t.Errorf("expected total 38, got %d", total)
		}
		if len(provs) != 1 {
			t.Errorf("expected 1 item, got %d", len(provs))
		}
		if provs[0].Nama != "DKI JAKARTA" {
			t.Errorf("expected DKI JAKARTA, got %s", provs[0].Nama)
		}

		// Ensure all expectations were met
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("there were unfulfilled expectations: %s", err)
		}
	})
}

func TestGetByKode(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to open sqlmock database: %s", err)
	}
	defer db.Close()

	repo := NewDaerahRepository(db)

	t.Run("GetProvinsiByKode found", func(t *testing.T) {
		rows := sqlmock.NewRows([]string{"kode", "nama", "lat", "lng"}).
			AddRow("32", "JAWA BARAT", -6.920, 107.604)
		mock.ExpectQuery("^SELECT kode, nama, lat, lng FROM nk_provinsi WHERE kode = \\$1$").
			WithArgs("32").
			WillReturnRows(rows)

		prov, err := repo.GetProvinsiByKode(context.Background(), "32")
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if prov == nil || prov.Nama != "JAWA BARAT" {
			t.Errorf("unexpected result: %+v", prov)
		}
	})

	t.Run("GetProvinsiByKode not found", func(t *testing.T) {
		mock.ExpectQuery("^SELECT kode, nama, lat, lng FROM nk_provinsi WHERE kode = \\$1$").
			WithArgs("99").
			WillReturnRows(sqlmock.NewRows([]string{"kode", "nama", "lat", "lng"}))

		prov, err := repo.GetProvinsiByKode(context.Background(), "99")
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if prov != nil {
			t.Errorf("expected nil, got %+v", prov)
		}
	})

	t.Run("GetKabKotaByKode found", func(t *testing.T) {
		rows := sqlmock.NewRows([]string{"kode", "nama", "lat", "lng", "kode_provinsi"}).
			AddRow("32.73", "KOTA BANDUNG", -6.917, 107.619, "32")
		mock.ExpectQuery("^SELECT kode, nama, lat, lng, kode_provinsi FROM nk_kabupaten_kota WHERE kode = \\$1$").
			WithArgs("32.73").
			WillReturnRows(rows)

		kab, err := repo.GetKabKotaByKode(context.Background(), "32.73")
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if kab == nil || kab.Nama != "KOTA BANDUNG" {
			t.Errorf("unexpected result: %+v", kab)
		}
	})

	t.Run("GetKecamatanByKode found", func(t *testing.T) {
		rows := sqlmock.NewRows([]string{"kode", "nama", "lat", "lng", "kode_kabupaten_kota"}).
			AddRow("32.73.01", "SUKASARI", -6.874, 107.589, "32.73")
		mock.ExpectQuery("^SELECT kode, nama, lat, lng, kode_kabupaten_kota FROM nk_kecamatan WHERE kode = \\$1$").
			WithArgs("32.73.01").
			WillReturnRows(rows)

		kec, err := repo.GetKecamatanByKode(context.Background(), "32.73.01")
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if kec == nil || kec.Nama != "SUKASARI" {
			t.Errorf("unexpected result: %+v", kec)
		}
	})

	t.Run("GetDesaKelurahanByKode found", func(t *testing.T) {
		rows := sqlmock.NewRows([]string{"kode", "nama", "lat", "lng", "kode_kecamatan", "kode_pos"}).
			AddRow("32.73.01.1001", "SARIJADI", -6.874, 107.589, "32.73.01", "40151")
		mock.ExpectQuery("^SELECT kode, nama, lat, lng, kode_kecamatan, COALESCE\\(kode_pos, ''\\) FROM nk_desa_kelurahan WHERE kode = \\$1$").
			WithArgs("32.73.01.1001").
			WillReturnRows(rows)

		desa, err := repo.GetDesaKelurahanByKode(context.Background(), "32.73.01.1001")
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if desa == nil || desa.Nama != "SARIJADI" || desa.KodePos != "40151" {
			t.Errorf("unexpected result: %+v", desa)
		}
	})
}

func TestEscapeLikePattern(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"jawa", "jawa"},
		{"%", `\%`},
		{"%%", `\%\%`},
		{"__", `\_\_`},
		{`\`, `\\`},
		{`100%_off\`, `100\%\_off\\`},
		{"a%b_c\\d", `a\%b\_c\\d`},
	}
	for _, tc := range cases {
		if got := escapeLikePattern(tc.in); got != tc.want {
			t.Errorf("escapeLikePattern(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestSearchWilayah(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to open sqlmock database: %s", err)
	}
	defer db.Close()

	repo := NewDaerahRepository(db)

	t.Run("Search with tipe provinsi", func(t *testing.T) {
		rows := sqlmock.NewRows([]string{"kode", "nama", "tipe", "lat", "lng", "kode_pos", "hierarki"}).
			AddRow("32", "JAWA BARAT", "provinsi", -6.920, 107.604, "", "JAWA BARAT")

		mock.ExpectQuery("SELECT kode, nama, 'provinsi' AS tipe").
			WithArgs("%jawa%", "jawa", "jawa").
			WillReturnRows(rows)

		items, total, err := repo.SearchWilayah(context.Background(), "jawa", "provinsi", 10, 0, false)
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if total != 0 {
			t.Errorf("expected 0 total for non-paginated, got %d", total)
		}
		if len(items) != 1 || items[0].Nama != "JAWA BARAT" {
			t.Errorf("unexpected items: %+v", items)
		}
	})
}

func TestSearchWilayahEscapesLikeWildcards(t *testing.T) {
	cases := []struct {
		name    string
		q       string
		tipe    string
		pattern string
		exact   string
		escaped string
		// desa/default also pass exact for kode_pos / ORDER BY equality
		extraExact bool
	}{
		{name: "percent wildcards", q: "%%", tipe: "provinsi", pattern: `%\%\%%`, exact: "%%", escaped: `\%\%`},
		{name: "underscore wildcards", q: "__", tipe: "provinsi", pattern: `%\_\_%`, exact: "__", escaped: `\_\_`},
		{name: "backslash", q: `\x`, tipe: "provinsi", pattern: `%\\x%`, exact: `\x`, escaped: `\\x`},
		{name: "mixed desa keeps raw exact for kode_pos", q: `100%_`, tipe: "desa-kel", pattern: `%100\%\_%`, exact: `100%_`, escaped: `100\%\_`, extraExact: true},
		{name: "default all types", q: "%_", tipe: "", pattern: `%\%\_%`, exact: "%_", escaped: `\%\_`, extraExact: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatalf("failed to open sqlmock database: %s", err)
			}
			defer db.Close()

			repo := NewDaerahRepository(db)
			rows := sqlmock.NewRows([]string{"kode", "nama", "tipe", "lat", "lng", "kode_pos", "hierarki"})

			var args []driver.Value
			if tc.extraExact {
				args = []driver.Value{tc.pattern, tc.exact, tc.exact, tc.escaped}
			} else {
				args = []driver.Value{tc.pattern, tc.exact, tc.escaped}
			}

			mock.ExpectQuery("(?i)SELECT").
				WithArgs(args...).
				WillReturnRows(rows)

			_, _, err = repo.SearchWilayah(context.Background(), tc.q, tc.tipe, 10, 0, false)
			if err != nil {
				t.Fatalf("expected no error, got %v", err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Errorf("unmet expectations (escaped args not used): %v", err)
			}
		})
	}
}

func TestSearchWilayahQueryUsesEscapeClause(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to open sqlmock database: %s", err)
	}
	defer db.Close()

	repo := NewDaerahRepository(db)
	rows := sqlmock.NewRows([]string{"kode", "nama", "tipe", "lat", "lng", "kode_pos", "hierarki"})

	// Require ESCAPE '\' on ILIKE and prefix LIKE; exact-equality stays on raw q ($2).
	mock.ExpectQuery(`(?s)ILIKE \$1 ESCAPE '\\'.*LIKE LOWER\(\$3\) \|\| '%' ESCAPE '\\'`). // regex: \\ matches one \
												WithArgs(`%\%\%%`, "%%", `\%\%`).
												WillReturnRows(rows)

	if _, _, err := repo.SearchWilayah(context.Background(), "%%", "provinsi", 10, 0, false); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestReverseGeocode(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to open sqlmock database: %s", err)
	}
	defer db.Close()

	repo := NewDaerahRepository(db)

	t.Run("Found within bounding box", func(t *testing.T) {
		rows := sqlmock.NewRows([]string{
			"p_kode", "p_nama",
			"kk_kode", "kk_nama",
			"kc_kode", "kc_nama",
			"d_kode", "d_nama", "d_kode_pos",
			"jarak_meter",
		}).AddRow("32", "JAWA BARAT", "32.73", "KOTA BANDUNG", "32.73.01", "SUKASARI", "32.73.01.1001", "SARIJADI", "40151", 123.456)

		mock.ExpectQuery("FROM nk_desa_kelurahan").
			WithArgs(-6.874, 107.589, sqlmock.AnyArg(), sqlmock.AnyArg()).
			WillReturnRows(rows)

		res, err := repo.ReverseGeocode(context.Background(), -6.874, 107.589)
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if res == nil {
			t.Fatal("expected result, got nil")
		}
		if res.DesaKelurahan.Nama != "SARIJADI" {
			t.Errorf("expected SARIJADI, got %s", res.DesaKelurahan.Nama)
		}
		if res.Provinsi.Nama != "JAWA BARAT" {
			t.Errorf("expected JAWA BARAT, got %s", res.Provinsi.Nama)
		}
		if res.JarakMeter != 123.46 {
			t.Errorf("expected 123.46, got %f", res.JarakMeter)
		}
	})
}

func TestListQueriesOrderByKode(t *testing.T) {
	type listFunc func(repo *DaerahRepository) error

	cases := []struct {
		name    string
		query   string
		args    []driver.Value
		columns []string
		call    listFunc
	}{
		{"GetProvinsi", "FROM nk_provinsi", nil, []string{"kode", "nama", "lat", "lng"},
			func(r *DaerahRepository) error {
				_, _, err := r.GetProvinsi(context.Background(), 10, 20, true)
				return err
			}},
		{"GetKabKota", "FROM nk_kabupaten_kota", nil, []string{"kode", "nama", "lat", "lng", "kode_provinsi"},
			func(r *DaerahRepository) error {
				_, _, err := r.GetKabKota(context.Background(), 10, 20, true)
				return err
			}},
		{"GetKabKotaByProvinsi", "FROM nk_kabupaten_kota WHERE kode_provinsi = \\$1", []driver.Value{"32"}, []string{"kode", "nama", "lat", "lng", "kode_provinsi"},
			func(r *DaerahRepository) error {
				_, _, err := r.GetKabKotaByProvinsi(context.Background(), "32", 10, 20, true)
				return err
			}},
		{"GetKecamatan", "FROM nk_kecamatan", nil, []string{"kode", "nama", "lat", "lng", "kode_kabupaten_kota"},
			func(r *DaerahRepository) error {
				_, _, err := r.GetKecamatan(context.Background(), 10, 20, true)
				return err
			}},
		{"GetKecamatanByKabKota", "FROM nk_kecamatan WHERE kode_kabupaten_kota = \\$1", []driver.Value{"32.01"}, []string{"kode", "nama", "lat", "lng", "kode_kabupaten_kota"},
			func(r *DaerahRepository) error {
				_, _, err := r.GetKecamatanByKabKota(context.Background(), "32.01", 10, 20, true)
				return err
			}},
		{"GetDesaKelurahan", "FROM nk_desa_kelurahan", nil, []string{"kode", "nama", "lat", "lng", "kode_kecamatan", "kode_pos"},
			func(r *DaerahRepository) error {
				_, _, err := r.GetDesaKelurahan(context.Background(), 10, 20, true)
				return err
			}},
		{"GetDesaKelurahanByKecamatan", "FROM nk_desa_kelurahan WHERE kode_kecamatan = \\$1", []driver.Value{"32.01.01"}, []string{"kode", "nama", "lat", "lng", "kode_kecamatan", "kode_pos"},
			func(r *DaerahRepository) error {
				_, _, err := r.GetDesaKelurahanByKecamatan(context.Background(), "32.01.01", 10, 20, true)
				return err
			}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatalf("failed to open sqlmock database: %s", err)
			}
			defer db.Close()
			mock.MatchExpectationsInOrder(false)

			repo := NewDaerahRepository(db)
			n := len(tc.args)
			mock.ExpectQuery("^SELECT COUNT\\(\\*\\) " + tc.query + "$").
				WithArgs(tc.args...).
				WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
			// Pages must come from a fixed order, so ORDER BY comes before LIMIT and OFFSET.
			dataQuery := fmt.Sprintf("^SELECT .* %s ORDER BY kode ASC LIMIT \\$%d OFFSET \\$%d$", tc.query, n+1, n+2)
			mock.ExpectQuery(dataQuery).
				WithArgs(append(append([]driver.Value{}, tc.args...), 10, 20)...).
				WillReturnRows(sqlmock.NewRows(tc.columns))

			if err := tc.call(repo); err != nil {
				t.Fatalf("expected no error, got %v", err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Errorf("unmet expectations: %v", err)
			}
		})
	}
}

func TestFetchPaginatedDataRowsErr(t *testing.T) {
	errIter := errors.New("connection reset during iteration")

	t.Run("without pagination", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("failed to open sqlmock database: %s", err)
		}
		defer db.Close()

		repo := NewDaerahRepository(db)
		rows := sqlmock.NewRows([]string{"kode", "nama", "lat", "lng"}).
			AddRow("11", "ACEH", 4.695135, 96.749399).
			AddRow("12", "SUMATERA UTARA", 2.115355, 99.545097).
			RowError(1, errIter)
		mock.ExpectQuery("^SELECT kode, nama, lat, lng FROM nk_provinsi ORDER BY kode ASC$").WillReturnRows(rows)

		provs, total, err := repo.GetProvinsi(context.Background(), 10, 0, false)
		if !errors.Is(err, errIter) {
			t.Fatalf("expected iteration error %v, got %v", errIter, err)
		}
		if provs != nil || total != 0 {
			t.Errorf("expected no data on error, got %d items, total %d", len(provs), total)
		}
	})

	t.Run("with pagination", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("failed to open sqlmock database: %s", err)
		}
		defer db.Close()
		mock.MatchExpectationsInOrder(false)

		repo := NewDaerahRepository(db)
		dataQuery := "^SELECT kode, nama, lat, lng FROM nk_provinsi ORDER BY kode ASC LIMIT \\$1 OFFSET \\$2$"

		// A first successful call caches the COUNT result, so the failing call
		// below only runs the data query and its error is reported deterministically.
		mock.ExpectQuery("^SELECT COUNT\\(\\*\\) FROM nk_provinsi$").
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(38))
		mock.ExpectQuery(dataQuery).
			WithArgs(10, 0).
			WillReturnRows(sqlmock.NewRows([]string{"kode", "nama", "lat", "lng"}).
				AddRow("11", "ACEH", 4.695135, 96.749399))
		if _, _, err := repo.GetProvinsi(context.Background(), 10, 0, true); err != nil {
			t.Fatalf("expected no error on first call, got %v", err)
		}

		rows := sqlmock.NewRows([]string{"kode", "nama", "lat", "lng"}).
			AddRow("11", "ACEH", 4.695135, 96.749399).
			AddRow("12", "SUMATERA UTARA", 2.115355, 99.545097).
			RowError(1, errIter)
		mock.ExpectQuery(dataQuery).
			WithArgs(10, 0).
			WillReturnRows(rows)

		provs, total, err := repo.GetProvinsi(context.Background(), 10, 0, true)
		if !errors.Is(err, errIter) {
			t.Fatalf("expected iteration error %v, got %v", errIter, err)
		}
		if provs != nil || total != 0 {
			t.Errorf("expected no data on error, got %d items, total %d", len(provs), total)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("unmet expectations: %v", err)
		}
	})
}

func TestDesaListsCoalescePostalCodes(t *testing.T) {
	for _, filtered := range []bool{false, true} {
		for _, paginated := range []bool{false, true} {
			t.Run(fmt.Sprintf("filtered=%t/paginated=%t", filtered, paginated), func(t *testing.T) {
				db, mock, err := sqlmock.New()
				if err != nil {
					t.Fatal(err)
				}
				defer db.Close()
				mock.MatchExpectationsInOrder(false)
				repo := NewDaerahRepository(db)
				query := "SELECT kode, nama, lat, lng, kode_kecamatan, COALESCE(kode_pos, '') FROM nk_desa_kelurahan"
				count := "SELECT COUNT(*) FROM nk_desa_kelurahan"
				var args []driver.Value
				if filtered {
					query += " WHERE kode_kecamatan = $1"
					count += " WHERE kode_kecamatan = $1"
					args = append(args, "32.01.01")
				}
				if paginated {
					mock.ExpectQuery(regexp.QuoteMeta(count)).WithArgs(args...).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))
				}
				query += " ORDER BY kode ASC"
				if paginated {
					query += fmt.Sprintf(" LIMIT $%d OFFSET $%d", len(args)+1, len(args)+2)
					args = append(args, 10, 20)
				}
				// sqlmock does not evaluate SQL: the empty string represents PostgreSQL's
				// COALESCE result for a NULL postal code. Require that expression above.
				rows := sqlmock.NewRows([]string{"kode", "nama", "lat", "lng", "kode_kecamatan", "kode_pos"}).
					AddRow("32.01.01.1001", "Example A", -6.0, 106.0, "32.01.01", "").
					AddRow("32.01.01.1002", "Example B", -6.1, 106.1, "32.01.01", "12345")
				mock.ExpectQuery("^" + regexp.QuoteMeta(query) + "$").WithArgs(args...).WillReturnRows(rows)
				var result []model.DesaKelurahan
				var total int
				if filtered {
					result, total, err = repo.GetDesaKelurahanByKecamatan(context.Background(), "32.01.01", 10, 20, paginated)
				} else {
					result, total, err = repo.GetDesaKelurahan(context.Background(), 10, 20, paginated)
				}
				if err != nil {
					t.Fatal(err)
				}
				if len(result) != 2 || result[0].KodePos != "" || result[1].KodePos != "12345" {
					t.Fatalf("unexpected postal codes: %+v", result)
				}
				wantTotal := 0
				if paginated {
					wantTotal = 2
				}
				if total != wantTotal {
					t.Errorf("total = %d, want %d", total, wantTotal)
				}
				if err := mock.ExpectationsWereMet(); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}

func TestReverseBoundingBoxCoversSearchRadius(t *testing.T) {
	for _, lat := range []float64{-11, -6.874, 0, 5.5, 6} {
		dLat, dLng := reverseBoundingBox(lat, MaxReverseGeocodeMeters)

		// 1 degree of latitude is ~111.2 km, so the box must reach 300 km north/south.
		if got := dLat * 111195; got < MaxReverseGeocodeMeters {
			t.Errorf("lat %v: box half-height %.0f m is smaller than %d m", lat, got, MaxReverseGeocodeMeters)
		}
		// East/west reach, measured along the parallel of the input point.
		eastWest := dLng * math.Pi / 180 * earthRadiusMeters * math.Cos(lat*math.Pi/180)
		if eastWest < MaxReverseGeocodeMeters-1 {
			t.Errorf("lat %v: box half-width %.0f m is smaller than %d m", lat, eastWest, MaxReverseGeocodeMeters)
		}
	}
}

func TestReverseBoundingBoxContainsSphericalCircle(t *testing.T) {
	const rad = math.Pi / 180
	d := float64(MaxReverseGeocodeMeters) / earthRadiusMeters
	for _, lat := range []float64{-11, -5.603762546796685, -3, 0, 5.5, 6} {
		_, dLng := reverseBoundingBox(lat, MaxReverseGeocodeMeters)
		maxOffset := 0.0
		for b := 0.0; b < 360; b += 0.001 {
			phi1 := lat * rad
			phi2 := math.Asin(math.Sin(phi1)*math.Cos(d) + math.Cos(phi1)*math.Sin(d)*math.Cos(b*rad))
			dl := math.Atan2(math.Sin(b*rad)*math.Sin(d)*math.Cos(phi1), math.Cos(d)-math.Sin(phi1)*math.Sin(phi2))
			maxOffset = math.Max(maxOffset, math.Abs(dl)/rad)
		}
		if dLng < maxOffset {
			t.Errorf("lat %v: half-width %.7f deg does not contain circle extent %.7f deg", lat, dLng, maxOffset)
		}
	}

	// Centroid reported in review: within 300 km of (-11, 128) but east of the old bound.
	_, dLng := reverseBoundingBox(-11, MaxReverseGeocodeMeters)
	if 130.74848-128 > dLng {
		t.Errorf("centroid at lng 130.74848 excluded: half-width %.7f", dLng)
	}

	// Near the poles the box falls back to the full longitude range.
	if _, dLng := reverseBoundingBox(89, MaxReverseGeocodeMeters); dLng != 180 {
		t.Errorf("polar half-width = %v, want 180", dLng)
	}
}

func TestReverseGeocodeBoxMatchesSearchRadius(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to open sqlmock database: %s", err)
	}
	defer db.Close()
	repo := NewDaerahRepository(db)

	const lat, lng = -3.0, 128.0
	dLat, dLng := reverseBoundingBox(lat, MaxReverseGeocodeMeters)
	if dLat < 2.5 {
		t.Fatalf("expected box of ~2.7 degrees for 300 km, got %f", dLat)
	}

	// Empty box: the repository must return nil without a second, full-table query.
	mock.ExpectQuery("lat BETWEEN \\$1 - \\$3 AND \\$1 \\+ \\$3").
		WithArgs(lat, lng, dLat, dLng).
		WillReturnRows(sqlmock.NewRows([]string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j"}))

	res, err := repo.ReverseGeocode(context.Background(), lat, lng)
	if err != nil || res != nil {
		t.Fatalf("expected nil, nil; got %v, %v", res, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestCountCacheBoundedEviction(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to open sqlmock database: %s", err)
	}
	defer db.Close()
	mock.MatchExpectationsInOrder(false)

	repo := NewDaerahRepositoryWithCacheSize(db, 2)

	countQuery := "^SELECT COUNT\\(\\*\\) FROM nk_kabupaten_kota WHERE kode_provinsi = \\$1$"
	dataQuery := "^SELECT kode, nama, lat, lng, kode_provinsi FROM nk_kabupaten_kota WHERE kode_provinsi = \\$1 ORDER BY kode ASC LIMIT \\$2 OFFSET \\$3$"

	expectBoth := func(kode string) {
		mock.ExpectQuery(countQuery).WithArgs(kode).
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
		mock.ExpectQuery(dataQuery).WithArgs(kode, 10, 0).
			WillReturnRows(sqlmock.NewRows([]string{"kode", "nama", "lat", "lng", "kode_provinsi"}).
				AddRow(kode+".01", "KAB", -6.0, 106.0, kode))
	}
	expectDataOnly := func(kode string) {
		mock.ExpectQuery(dataQuery).WithArgs(kode, 10, 0).
			WillReturnRows(sqlmock.NewRows([]string{"kode", "nama", "lat", "lng", "kode_provinsi"}).
				AddRow(kode+".01", "KAB", -6.0, 106.0, kode))
	}

	// 1. Isi cache untuk "11" dan "12".
	expectBoth("11")
	if _, _, err := repo.GetKabKotaByProvinsi(context.Background(), "11", 10, 0, true); err != nil {
		t.Fatalf("query 11 failed: %v", err)
	}
	expectBoth("12")
	if _, _, err := repo.GetKabKotaByProvinsi(context.Background(), "12", 10, 0, true); err != nil {
		t.Fatalf("query 12 failed: %v", err)
	}

	// 2. Akses "11" lagi -> hit cache COUNT, jadikan MRU sehingga "12" menjadi LRU.
	expectDataOnly("11")
	if _, _, err := repo.GetKabKotaByProvinsi(context.Background(), "11", 10, 0, true); err != nil {
		t.Fatalf("cached query 11 failed: %v", err)
	}

	// 3. Tambah "13" pada kapasitas 2 -> eviksi "12".
	expectBoth("13")
	if _, _, err := repo.GetKabKotaByProvinsi(context.Background(), "13", 10, 0, true); err != nil {
		t.Fatalf("query 13 failed: %v", err)
	}

	// 4. "11" masih ada di cache (hanya data query), sedangkan "12" harus query COUNT(*) lagi.
	expectDataOnly("11")
	if _, _, err := repo.GetKabKotaByProvinsi(context.Background(), "11", 10, 0, true); err != nil {
		t.Fatalf("second cached query 11 failed: %v", err)
	}
	expectBoth("12")
	if _, _, err := repo.GetKabKotaByProvinsi(context.Background(), "12", 10, 0, true); err != nil {
		t.Fatalf("re-query 12 after eviction failed: %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}
