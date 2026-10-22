/*
Copyright The Guard Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package server

import (
	"errors"
	"strings"
	"testing"
	"time"
)

type fakeNTP struct {
	results []error
	offset  time.Duration
	calls   int
	sleeps  int
	now     time.Time
}

func (f *fakeNTP) queryTime(string) (time.Time, error) {
	err := f.results[f.calls]
	f.calls++
	if err != nil {
		return time.Time{}, err
	}
	return f.now.Add(f.offset), nil
}

func (f *fakeNTP) check(limit time.Duration) error {
	return checkClockSkew("ntp.test", limit, f.queryTime, func() time.Time { return f.now }, func(time.Duration) { f.sleeps++ })
}

func TestCheckClockSkewRetriesQueryFailures(t *testing.T) {
	timeout := errors.New("read udp: i/o timeout")
	f := &fakeNTP{results: []error{timeout, timeout, nil}, offset: time.Second, now: time.Unix(1000, 0)}
	if err := f.check(2 * time.Minute); err != nil {
		t.Fatalf("expected success after retries, got %v", err)
	}
	if f.calls != 3 || f.sleeps != 2 {
		t.Fatalf("expected 3 queries and 2 sleeps, got %d and %d", f.calls, f.sleeps)
	}
}

func TestCheckClockSkewFailsWhenAllQueriesFail(t *testing.T) {
	timeout := errors.New("read udp: i/o timeout")
	f := &fakeNTP{results: []error{timeout, timeout, timeout}, now: time.Unix(1000, 0)}
	err := f.check(2 * time.Minute)
	if err == nil || !errors.Is(err, timeout) {
		t.Fatalf("expected wrapped timeout error, got %v", err)
	}
	if f.calls != ntpQueryAttempts || f.sleeps != ntpQueryAttempts-1 {
		t.Fatalf("expected %d queries and %d sleeps, got %d and %d", ntpQueryAttempts, ntpQueryAttempts-1, f.calls, f.sleeps)
	}
}

func TestCheckClockSkewRejectsLargeSkewWithoutRetry(t *testing.T) {
	for _, offset := range []time.Duration{3 * time.Minute, -3 * time.Minute} {
		f := &fakeNTP{results: []error{nil, nil, nil}, offset: offset, now: time.Unix(1000, 0)}
		err := f.check(2 * time.Minute)
		if err == nil || !strings.Contains(err.Error(), "time skew") {
			t.Fatalf("offset %v: expected skew error, got %v", offset, err)
		}
		if f.calls != 1 || f.sleeps != 0 {
			t.Fatalf("offset %v: expected 1 query and no sleep, got %d and %d", offset, f.calls, f.sleeps)
		}
	}
}
