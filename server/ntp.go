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
	"fmt"
	"time"

	"github.com/beevik/ntp"
	"github.com/spf13/pflag"
	"k8s.io/klog/v2"
)

const (
	// ntpQueryAttempts and ntpRetryDelay make one lost UDP packet harmless.
	// Guard still exits when the skew is too large or every attempt fails.
	ntpQueryAttempts = 3
	ntpRetryDelay    = 10 * time.Second
)

type NTPOptions struct {
	NTPServer    string
	MaxClodkSkew time.Duration
	Interval     time.Duration
}

func NewNTPOptions() NTPOptions {
	return NTPOptions{
		NTPServer:    "0.pool.ntp.org",
		MaxClodkSkew: 2 * time.Minute,
		Interval:     10 * time.Minute,
	}
}

func (o *NTPOptions) AddFlags(fs *pflag.FlagSet) {
	fs.StringVar(&o.NTPServer, "ntp-server", o.NTPServer, "Address of NTP serer used to check clock skew")
	fs.DurationVar(&o.MaxClodkSkew, "max-clock-skew", o.MaxClodkSkew, "Max acceptable clock skew for server clock")
	fs.DurationVar(&o.Interval, "clock-check-interval", o.Interval, "Interval between checking time against NTP servers, set to 0 to disable checks")
}

func (o NTPOptions) ToArgs() []string {
	var args []string

	if o.MaxClodkSkew > 0 {
		args = append(args, fmt.Sprintf("--max-clock-skew=%v", o.MaxClodkSkew))
	}
	if o.Interval > 0 {
		args = append(args, fmt.Sprintf("--clock-check-interval=%v", o.Interval))
	}

	return args
}

func (o *NTPOptions) Validate() []error {
	return nil
}

func (o *NTPOptions) Enabled() bool {
	return o.Interval > 0
}

// CheckClockSkew compares the local clock with the NTP server. A query
// failure is retried up to ntpQueryAttempts times; a skew above the limit is
// returned at once.
func (o NTPOptions) CheckClockSkew() error {
	return checkClockSkew(o.NTPServer, o.MaxClodkSkew, ntp.Time, time.Now, time.Sleep)
}

func checkClockSkew(
	server string,
	limit time.Duration,
	queryTime func(string) (time.Time, error),
	now func() time.Time,
	sleep func(time.Duration),
) error {
	var err error
	for attempt := 1; attempt <= ntpQueryAttempts; attempt++ {
		var t time.Time
		if t, err = queryTime(server); err == nil {
			n := now()
			d := n.Sub(t)
			if d < 0 {
				d = -d
			}
			if d > limit {
				return fmt.Errorf("time skew between NTP(%v) and machine(%v) is %v, limit %v", t, n, d, limit)
			}
			return nil
		}
		klog.Warningf("NTP query to %s failed (attempt %d/%d): %v", server, attempt, ntpQueryAttempts, err)
		if attempt < ntpQueryAttempts {
			sleep(ntpRetryDelay)
		}
	}
	return fmt.Errorf("NTP query to %s failed %d times: %w", server, ntpQueryAttempts, err)
}
