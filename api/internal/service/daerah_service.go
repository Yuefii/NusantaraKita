package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/sync/singleflight"

	"nusantarakita/internal/cache"
	"nusantarakita/internal/model"
	"nusantarakita/internal/repository"
)

var (
	ErrNotFound         = errors.New("tidak ditemukan data")
	ErrBadRequest       = errors.New("parameter tidak valid")
	ErrQueryTooShort    = errors.New("parameter 'q' minimal 2 karakter")
	ErrOutsideIndonesia = errors.New("koordinat berada di luar wilayah Indonesia")

	errPaginationDisabled = fmt.Errorf("%w: parameter pagination=false tidak didukung pada endpoint ini", ErrBadRequest)
)

type ErrPageExceeded struct {
	MaxPage int
}

func (e ErrPageExceeded) Error() string {
	return fmt.Sprintf("nomor halaman melebihi total halaman. Halaman maksimum adalah %d", e.MaxPage)
}

const (
	defaultUpstashWriteConcurrency = 16
	defaultUpstashWriteTimeout     = 5 * time.Second
)

type DaerahService struct {
	repo                *repository.DaerahRepository
	cdnBaseURL          string
	upstashURL          string
	upstashToken        string
	httpClient          *http.Client
	localCache          *cache.BoundedCache[any]
	cacheGroup          singleflight.Group
	upstashSem          chan struct{}
	upstashWriteTimeout time.Duration
}

func NewDaerahService(repo *repository.DaerahRepository) *DaerahService {
	maxEntries := cache.ParseMaxEntries("LOCAL_CACHE_MAX_ENTRIES", cache.DefaultMaxEntries)
	return NewDaerahServiceWithCacheSize(repo, maxEntries)
}

// NewDaerahServiceWithCacheSize membuat DaerahService dengan kapasitas localCache tertentu.
func NewDaerahServiceWithCacheSize(repo *repository.DaerahRepository, maxEntries int) *DaerahService {
	cdnBaseURL := os.Getenv("CDN_BASE_URL")
	if cdnBaseURL == "" {
		cdnBaseURL = "https://cdn.jsdelivr.net/gh/yuefii/NusantaraKita@main/geojson"
	}

	return &DaerahService{
		repo:                repo,
		cdnBaseURL:          cdnBaseURL,
		upstashURL:          os.Getenv("UPSTASH_REDIS_REST_URL"),
		upstashToken:        os.Getenv("UPSTASH_REDIS_REST_TOKEN"),
		httpClient:          &http.Client{Timeout: 5 * time.Second},
		localCache:          cache.NewBoundedCache[any](maxEntries, 24*time.Hour),
		upstashSem:          make(chan struct{}, defaultUpstashWriteConcurrency),
		upstashWriteTimeout: defaultUpstashWriteTimeout,
	}
}

// pageOffset returns (halaman-1)*limit, capped at math.MaxInt instead of
// overflowing into a negative OFFSET for very large page numbers.
func pageOffset(limit, halaman int) int {
	if halaman-1 > math.MaxInt/limit {
		return math.MaxInt
	}
	return (halaman - 1) * limit
}

// buildResponse wraps the pagination calculation, empty data checks, and response formatting generically
func buildResponse[T any](data []T, limit, halaman, totalItem int, pagination bool) (any, error) {
	// Check the page bound first: a page past the end returns no rows.
	// Written this way so a huge limit cannot overflow.
	totalHalaman := 0
	if totalItem > 0 {
		totalHalaman = (totalItem-1)/limit + 1
	}
	if pagination && halaman > totalHalaman && totalHalaman > 0 {
		return nil, ErrPageExceeded{MaxPage: totalHalaman}
	}

	if len(data) == 0 {
		return nil, ErrNotFound
	}

	if !pagination {
		return model.PaginatedResponse[T]{Data: data}, nil
	}

	meta := &model.PaginationMeta{
		TotalItem:      totalItem,
		TotalHalaman:   totalHalaman,
		HalamanSaatIni: halaman,
		UkuranHalaman:  limit,
	}

	return model.PaginatedResponse[T]{
		Pagination: meta,
		Data:       data,
	}, nil
}

func (s *DaerahService) getFromUpstash(ctx context.Context, cacheKey string) (json.RawMessage, bool) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s/get/%s", s.upstashURL, url.PathEscape(cacheKey)), nil)
	if err != nil {
		return nil, false
	}
	req.Header.Set("Authorization", "Bearer "+s.upstashToken)

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, false
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, false
	}

	var upstashResp struct {
		Result string `json:"result"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&upstashResp); err != nil || upstashResp.Result == "" {
		return nil, false
	}

	return json.RawMessage(upstashResp.Result), true
}

func (s *DaerahService) setInUpstash(cacheKey string, result any) {
	resultBytes, err := json.Marshal(result)
	if err != nil {
		return
	}

	// Upstash array format for POST: ["SET", "key", "value", "EX", seconds]
	payload := []interface{}{"SET", cacheKey, string(resultBytes), "EX", 86400} // 24 hours
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return
	}

	if s.upstashSem != nil {
		select {
		case s.upstashSem <- struct{}{}:
		default:
			// Drop async cache write when concurrency limit is reached to prevent unbounded goroutine buildup.
			return
		}
	}

	writeTimeout := s.upstashWriteTimeout
	if writeTimeout <= 0 {
		writeTimeout = defaultUpstashWriteTimeout
	}

	// Fire and forget with bounded concurrency and explicit timeout
	go func() {
		if s.upstashSem != nil {
			defer func() { <-s.upstashSem }()
		}

		ctx, cancel := context.WithTimeout(context.Background(), writeTimeout)
		defer cancel()

		req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.upstashURL, bytes.NewReader(payloadBytes))
		if err != nil {
			return
		}
		req.Header.Set("Authorization", "Bearer "+s.upstashToken)
		req.Header.Set("Content-Type", "application/json")

		postResp, postErr := s.httpClient.Do(req)
		if postErr == nil {
			postResp.Body.Close()
		}
	}()
}

// withCache checks in-memory L1 cache first, then deduplicates concurrent L2/fetcher lookups via singleflight.
func (s *DaerahService) withCache(ctx context.Context, cacheKey string, fetcher func() (any, error)) (any, error) {
	// 1. Check in-memory L1 cache first to avoid unnecessary Upstash network round-trips.
	if cached, found := s.localCache.Get(cacheKey); found {
		return cached, nil
	}

	useRedis := s.upstashURL != "" && s.upstashToken != ""

	v, err, _ := s.cacheGroup.Do(cacheKey, func() (any, error) {
		if cached, found := s.localCache.Get(cacheKey); found {
			return cached, nil
		}

		// 2. Try to get from Upstash Redis (L2)
		if useRedis {
			if raw, ok := s.getFromUpstash(context.WithoutCancel(ctx), cacheKey); ok {
				s.localCache.Set(cacheKey, raw)
				return raw, nil
			}
		}

		// 3. Fetch fresh data
		result, err := fetcher()
		if err != nil {
			return nil, err
		}

		// 4. Store in Local Cache (L1) and Upstash (L2) if configured
		s.localCache.Set(cacheKey, result)
		if useRedis {
			s.setInUpstash(cacheKey, result)
		}

		return result, nil
	})
	if err != nil {
		return nil, err
	}

	return v, nil
}

func (s *DaerahService) geojsonURL(dir, kode string) string {
	return fmt.Sprintf("%s/%s/%s.geojson", s.cdnBaseURL, dir, kode)
}

// fetchList wraps caching, pagination offset, GeoJSON URL population, and response building for list endpoints.
func fetchList[T any](
	s *DaerahService,
	ctx context.Context,
	cacheKey, geojsonDir string,
	limit, halaman int,
	pagination bool,
	repoCall func(offset int) ([]T, int, error),
	kodeOf func(*T) string,
	setGeojson func(*T, string),
) (any, error) {
	return s.withCache(ctx, cacheKey, func() (any, error) {
		offset := pageOffset(limit, halaman)
		data, totalItem, err := repoCall(offset)
		if err != nil {
			return nil, err
		}

		for i := range data {
			setGeojson(&data[i], s.geojsonURL(geojsonDir, kodeOf(&data[i])))
		}

		return buildResponse(data, limit, halaman, totalItem, pagination)
	})
}

// fetchDetail wraps caching, not-found checking, and GeoJSON URL population for detail-by-code endpoints.
func fetchDetail[T any](
	s *DaerahService,
	ctx context.Context,
	cacheKey, geojsonDir string,
	repoCall func() (*T, error),
	kodeOf func(*T) string,
	setGeojson func(*T, string),
) (any, error) {
	return s.withCache(ctx, cacheKey, func() (any, error) {
		data, err := repoCall()
		if err != nil {
			return nil, err
		}
		if data == nil {
			return nil, ErrNotFound
		}

		setGeojson(data, s.geojsonURL(geojsonDir, kodeOf(data)))
		return model.SingleResponse[*T]{Data: data}, nil
	})
}

func provinsiKode(p *model.Provinsi) string          { return p.Kode }
func provinsiSetGeojson(p *model.Provinsi, u string) { p.GeojsonURL = u }

func kabKotaKode(k *model.KabupatenKota) string          { return k.Kode }
func kabKotaSetGeojson(k *model.KabupatenKota, u string) { k.GeojsonURL = u }

func kecamatanKode(k *model.Kecamatan) string          { return k.Kode }
func kecamatanSetGeojson(k *model.Kecamatan, u string) { k.GeojsonURL = u }

func desaKelKode(d *model.DesaKelurahan) string          { return d.Kode }
func desaKelSetGeojson(d *model.DesaKelurahan, u string) { d.GeojsonURL = u }

func (s *DaerahService) GetProvinsi(ctx context.Context, limit, halaman int, pagination bool) (any, error) {
	cacheKey := fmt.Sprintf("provinsi_%d_%d_%v", limit, halaman, pagination)
	return fetchList(s, ctx, cacheKey, "provinsi", limit, halaman, pagination, func(offset int) ([]model.Provinsi, int, error) {
		return s.repo.GetProvinsi(ctx, limit, offset, pagination)
	}, provinsiKode, provinsiSetGeojson)
}

func (s *DaerahService) GetKabKota(ctx context.Context, limit, halaman int, pagination bool) (any, error) {
	cacheKey := fmt.Sprintf("kabkota_%d_%d_%v", limit, halaman, pagination)
	return fetchList(s, ctx, cacheKey, "kabupaten_kota", limit, halaman, pagination, func(offset int) ([]model.KabupatenKota, int, error) {
		return s.repo.GetKabKota(ctx, limit, offset, pagination)
	}, kabKotaKode, kabKotaSetGeojson)
}

func (s *DaerahService) GetKabKotaByProvinsi(ctx context.Context, kodeProv string, limit, halaman int, pagination bool) (any, error) {
	cacheKey := fmt.Sprintf("kabkota_prov_%s_%d_%d_%v", kodeProv, limit, halaman, pagination)
	return fetchList(s, ctx, cacheKey, "kabupaten_kota", limit, halaman, pagination, func(offset int) ([]model.KabupatenKota, int, error) {
		return s.repo.GetKabKotaByProvinsi(ctx, kodeProv, limit, offset, pagination)
	}, kabKotaKode, kabKotaSetGeojson)
}

func (s *DaerahService) GetKecamatan(ctx context.Context, limit, halaman int, pagination bool) (any, error) {
	if !pagination {
		return nil, errPaginationDisabled
	}
	cacheKey := fmt.Sprintf("kecamatan_%d_%d_%v", limit, halaman, pagination)
	return fetchList(s, ctx, cacheKey, "kecamatan", limit, halaman, pagination, func(offset int) ([]model.Kecamatan, int, error) {
		return s.repo.GetKecamatan(ctx, limit, offset, pagination)
	}, kecamatanKode, kecamatanSetGeojson)
}

func (s *DaerahService) GetKecamatanByKabKota(ctx context.Context, kodeKab string, limit, halaman int, pagination bool) (any, error) {
	cacheKey := fmt.Sprintf("kecamatan_kab_%s_%d_%d_%v", kodeKab, limit, halaman, pagination)
	return fetchList(s, ctx, cacheKey, "kecamatan", limit, halaman, pagination, func(offset int) ([]model.Kecamatan, int, error) {
		return s.repo.GetKecamatanByKabKota(ctx, kodeKab, limit, offset, pagination)
	}, kecamatanKode, kecamatanSetGeojson)
}

func (s *DaerahService) GetDesaKelurahan(ctx context.Context, limit, halaman int, pagination bool) (any, error) {
	if !pagination {
		return nil, errPaginationDisabled
	}
	cacheKey := fmt.Sprintf("desa_%d_%d_%v", limit, halaman, pagination)
	return fetchList(s, ctx, cacheKey, "desa_kelurahan", limit, halaman, pagination, func(offset int) ([]model.DesaKelurahan, int, error) {
		return s.repo.GetDesaKelurahan(ctx, limit, offset, pagination)
	}, desaKelKode, desaKelSetGeojson)
}

func (s *DaerahService) GetDesaKelurahanByKecamatan(ctx context.Context, kodeKec string, limit, halaman int, pagination bool) (any, error) {
	cacheKey := fmt.Sprintf("desa_kec_%s_%d_%d_%v", kodeKec, limit, halaman, pagination)
	return fetchList(s, ctx, cacheKey, "desa_kelurahan", limit, halaman, pagination, func(offset int) ([]model.DesaKelurahan, int, error) {
		return s.repo.GetDesaKelurahanByKecamatan(ctx, kodeKec, limit, offset, pagination)
	}, desaKelKode, desaKelSetGeojson)
}

// ---------------- Detail By Kode ----------------

func (s *DaerahService) GetProvinsiByKode(ctx context.Context, kode string) (any, error) {
	cacheKey := fmt.Sprintf("provinsi_detail_%s", kode)
	return fetchDetail(s, ctx, cacheKey, "provinsi", func() (*model.Provinsi, error) {
		return s.repo.GetProvinsiByKode(ctx, kode)
	}, provinsiKode, provinsiSetGeojson)
}

func (s *DaerahService) GetKabKotaByKode(ctx context.Context, kode string) (any, error) {
	cacheKey := fmt.Sprintf("kabkota_detail_%s", kode)
	return fetchDetail(s, ctx, cacheKey, "kabupaten_kota", func() (*model.KabupatenKota, error) {
		return s.repo.GetKabKotaByKode(ctx, kode)
	}, kabKotaKode, kabKotaSetGeojson)
}

func (s *DaerahService) GetKecamatanByKode(ctx context.Context, kode string) (any, error) {
	cacheKey := fmt.Sprintf("kecamatan_detail_%s", kode)
	return fetchDetail(s, ctx, cacheKey, "kecamatan", func() (*model.Kecamatan, error) {
		return s.repo.GetKecamatanByKode(ctx, kode)
	}, kecamatanKode, kecamatanSetGeojson)
}

func (s *DaerahService) GetDesaKelurahanByKode(ctx context.Context, kode string) (any, error) {
	cacheKey := fmt.Sprintf("desa_detail_%s", kode)
	return fetchDetail(s, ctx, cacheKey, "desa_kelurahan", func() (*model.DesaKelurahan, error) {
		return s.repo.GetDesaKelurahanByKode(ctx, kode)
	}, desaKelKode, desaKelSetGeojson)
}

// ---------------- Search / Autocomplete ----------------

func (s *DaerahService) SearchWilayah(ctx context.Context, q, tipe string, limit, halaman int, pagination bool) (any, error) {
	q = strings.TrimSpace(q)
	if utf8.RuneCountInString(q) < 2 {
		return nil, ErrQueryTooShort
	}
	switch tipe {
	case "", "provinsi", "kab-kota", "kabupaten_kota", "kecamatan", "desa-kel", "desa_kelurahan":
	default:
		return nil, ErrBadRequest
	}
	if !pagination {
		return nil, errPaginationDisabled
	}

	cacheKey := fmt.Sprintf("search_%s_%s_%d_%d_%v", q, tipe, limit, halaman, pagination)
	return s.withCache(ctx, cacheKey, func() (any, error) {
		offset := pageOffset(limit, halaman)
		data, totalItem, err := s.repo.SearchWilayah(ctx, q, tipe, limit, offset, pagination)
		if err != nil {
			return nil, err
		}

		for i := range data {
			switch data[i].Tipe {
			case "provinsi":
				data[i].GeojsonURL = fmt.Sprintf("%s/provinsi/%s.geojson", s.cdnBaseURL, data[i].Kode)
			case "kabupaten_kota":
				data[i].GeojsonURL = fmt.Sprintf("%s/kabupaten_kota/%s.geojson", s.cdnBaseURL, data[i].Kode)
			case "kecamatan":
				data[i].GeojsonURL = fmt.Sprintf("%s/kecamatan/%s.geojson", s.cdnBaseURL, data[i].Kode)
			case "desa_kelurahan":
				data[i].GeojsonURL = fmt.Sprintf("%s/desa_kelurahan/%s.geojson", s.cdnBaseURL, data[i].Kode)
			}
		}

		return buildResponse(data, limit, halaman, totalItem, pagination)
	})
}

// ---------------- Reverse Geocoding ----------------

func (s *DaerahService) ReverseGeocode(ctx context.Context, lat, lng float64) (any, error) {
	// Quick boundary check for Indonesian coordinates
	if lat < -15.0 || lat > 10.0 || lng < 90.0 || lng > 145.0 {
		return nil, ErrOutsideIndonesia
	}

	// The cached value holds the input coordinate and the distance to it, so the
	// key must identify the exact input. Rounding would hand one request the
	// koordinat and jarak_meter of another.
	cacheKey := fmt.Sprintf("reverse_%s_%s",
		strconv.FormatFloat(lat, 'f', -1, 64), strconv.FormatFloat(lng, 'f', -1, 64))
	return s.withCache(ctx, cacheKey, func() (any, error) {
		res, err := s.repo.ReverseGeocode(ctx, lat, lng)
		if err != nil {
			return nil, err
		}
		if res == nil || res.JarakMeter > repository.MaxReverseGeocodeMeters {
			return nil, ErrOutsideIndonesia
		}

		res.Provinsi.GeojsonURL = fmt.Sprintf("%s/provinsi/%s.geojson", s.cdnBaseURL, res.Provinsi.Kode)
		res.KabupatenKota.GeojsonURL = fmt.Sprintf("%s/kabupaten_kota/%s.geojson", s.cdnBaseURL, res.KabupatenKota.Kode)
		res.Kecamatan.GeojsonURL = fmt.Sprintf("%s/kecamatan/%s.geojson", s.cdnBaseURL, res.Kecamatan.Kode)
		res.DesaKelurahan.GeojsonURL = fmt.Sprintf("%s/desa_kelurahan/%s.geojson", s.cdnBaseURL, res.DesaKelurahan.Kode)

		return model.SingleResponse[*model.ReverseGeocodeResult]{Data: res}, nil
	})
}
