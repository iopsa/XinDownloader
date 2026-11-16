package main

import (
	"sync"
	"time"
)

// job mirrors the JSON object the frontend polls from /api/status/:jobId.
type job struct {
	Status   string  `json:"status"`
	Progress float64 `json:"progress"`
	FileURL  *string `json:"fileUrl"`
	Error    *string `json:"error"`
}

type dailyCount struct {
	date  string
	count int
}

// jobManager is the in-memory job store (lightweight, TTL-cleaned), guarded
// by a mutex because downloads finalize from their own goroutines while HTTP
// handlers read the same map concurrently.
type jobManager struct {
	mu       sync.Mutex
	jobs     map[string]*job
	ipDaily  map[string]*dailyCount
	ipActive map[string]map[string]bool
}

func newJobManager() *jobManager {
	return &jobManager{
		jobs:     make(map[string]*job),
		ipDaily:  make(map[string]*dailyCount),
		ipActive: make(map[string]map[string]bool),
	}
}

// todayKey uses UTC to match the frontend's date key.
func todayKey() string {
	return time.Now().UTC().Format("2006-01-02")
}

func (jm *jobManager) create(id string) {
	jm.mu.Lock()
	defer jm.mu.Unlock()
	jm.jobs[id] = &job{Status: "downloading", Progress: 0, FileURL: nil, Error: nil}
}

func (jm *jobManager) get(id string) (job, bool) {
	jm.mu.Lock()
	defer jm.mu.Unlock()
	j, ok := jm.jobs[id]
	if !ok {
		return job{}, false
	}
	return *j, true
}

func (jm *jobManager) setProgress(id string, value float64) {
	jm.mu.Lock()
	defer jm.mu.Unlock()
	if j, ok := jm.jobs[id]; ok {
		j.Progress = value
	}
}

func (jm *jobManager) registerDaily(ip string) int {
	jm.mu.Lock()
	defer jm.mu.Unlock()
	k := todayKey()
	if len(jm.ipDaily) > 4096 {
		// Keep the quota table bounded: drop counters from previous days.
		for key, v := range jm.ipDaily {
			if v.date != k {
				delete(jm.ipDaily, key)
			}
		}
	}
	dc, ok := jm.ipDaily[ip]
	if !ok || dc.date != k {
		dc = &dailyCount{date: k}
		jm.ipDaily[ip] = dc
	}
	dc.count++
	return dc.count
}

func (jm *jobManager) activeCount(ip string) int {
	jm.mu.Lock()
	defer jm.mu.Unlock()
	return len(jm.ipActive[ip])
}

func (jm *jobManager) addActive(ip, id string) {
	jm.mu.Lock()
	defer jm.mu.Unlock()
	if jm.ipActive[ip] == nil {
		jm.ipActive[ip] = make(map[string]bool)
	}
	jm.ipActive[ip][id] = true
}

// finishJob finalizes a job and schedules its removal after jobTTL.
func (jm *jobManager) finishJob(id, ip, status string, errMsg *string, fileURL *string) {
	jm.mu.Lock()
	j, ok := jm.jobs[id]
	if ok {
		j.Status = status
		j.Error = errMsg
		if status == "completed" {
			j.Progress = 100
		}
		if fileURL != nil {
			j.FileURL = fileURL
		}
	}
	delete(jm.ipActive[ip], id)
	if len(jm.ipActive[ip]) == 0 {
		delete(jm.ipActive, ip)
	}
	jm.mu.Unlock()

	if !ok {
		return
	}
	time.AfterFunc(jobTTL, func() {
		jm.mu.Lock()
		delete(jm.jobs, id)
		jm.mu.Unlock()
	})
}
