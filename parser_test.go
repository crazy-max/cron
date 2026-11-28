package cron

import (
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

var secondParser = NewParser(Second | Minute | Hour | Dom | Month | DowOptional | Descriptor)

func TestRange(t *testing.T) {
	zero := uint64(0)
	ranges := []struct {
		expr     string
		min, max uint
		expected uint64
		err      string
	}{
		{
			expr:     "5",
			min:      0,
			max:      7,
			expected: 1 << 5,
			err:      "",
		},
		{
			expr:     "0",
			min:      0,
			max:      7,
			expected: 1 << 0,
			err:      "",
		},
		{
			expr:     "7",
			min:      0,
			max:      7,
			expected: 1 << 7,
			err:      "",
		},

		{
			expr:     "5-5",
			min:      0,
			max:      7,
			expected: 1 << 5,
			err:      "",
		},
		{
			expr:     "5-6",
			min:      0,
			max:      7,
			expected: 1<<5 | 1<<6,
			err:      "",
		},
		{
			expr:     "5-7",
			min:      0,
			max:      7,
			expected: 1<<5 | 1<<6 | 1<<7,
			err:      "",
		},

		{
			expr:     "5-6/2",
			min:      0,
			max:      7,
			expected: 1 << 5,
			err:      "",
		},
		{
			expr:     "5-7/2",
			min:      0,
			max:      7,
			expected: 1<<5 | 1<<7,
			err:      "",
		},
		{
			expr:     "5-7/1",
			min:      0,
			max:      7,
			expected: 1<<5 | 1<<6 | 1<<7,
			err:      "",
		},

		{
			expr:     "*",
			min:      1,
			max:      3,
			expected: 1<<1 | 1<<2 | 1<<3 | starBit,
			err:      "",
		},
		{
			expr:     "*/2",
			min:      1,
			max:      3,
			expected: 1<<1 | 1<<3,
			err:      "",
		},

		{
			expr:     "5--5",
			min:      0,
			max:      0,
			expected: zero,
			err:      "too many hyphens",
		},
		{
			expr:     "jan-x",
			min:      0,
			max:      0,
			expected: zero,
			err:      "failed to parse int from",
		},
		{
			expr:     "2-x",
			min:      1,
			max:      5,
			expected: zero,
			err:      "failed to parse int from",
		},
		{
			expr:     "*/-12",
			min:      0,
			max:      0,
			expected: zero,
			err:      "negative number",
		},
		{
			expr:     "*//2",
			min:      0,
			max:      0,
			expected: zero,
			err:      "too many slashes",
		},
		{
			expr:     "1",
			min:      3,
			max:      5,
			expected: zero,
			err:      "below minimum",
		},
		{
			expr:     "6",
			min:      3,
			max:      5,
			expected: zero,
			err:      "above maximum",
		},
		{
			expr:     "5-3",
			min:      3,
			max:      5,
			expected: zero,
			err:      "beyond end of range",
		},
		{
			expr:     "*/0",
			min:      0,
			max:      0,
			expected: zero,
			err:      "should be a positive number",
		},
	}

	for _, c := range ranges {
		actual, err := getRange(c.expr, bounds{min: c.min, max: c.max})
		if len(c.err) != 0 && (err == nil || !strings.Contains(err.Error(), c.err)) {
			t.Errorf("%s => expected %v, got %v", c.expr, c.err, err)
		}
		if len(c.err) == 0 && err != nil {
			t.Errorf("%s => unexpected error %v", c.expr, err)
		}
		if actual != c.expected {
			t.Errorf("%s => expected %d, got %d", c.expr, c.expected, actual)
		}
	}
}

func TestField(t *testing.T) {
	fields := []struct {
		expr     string
		min, max uint
		expected uint64
	}{
		{
			expr:     "5",
			min:      1,
			max:      7,
			expected: 1 << 5,
		},
		{
			expr:     "5,6",
			min:      1,
			max:      7,
			expected: 1<<5 | 1<<6,
		},
		{
			expr:     "5,6,7",
			min:      1,
			max:      7,
			expected: 1<<5 | 1<<6 | 1<<7,
		},
		{
			expr:     "1,5-7/2,3",
			min:      1,
			max:      7,
			expected: 1<<1 | 1<<5 | 1<<7 | 1<<3,
		},
	}

	for _, c := range fields {
		actual, _ := getField(c.expr, bounds{min: c.min, max: c.max})
		if actual != c.expected {
			t.Errorf("%s => expected %d, got %d", c.expr, c.expected, actual)
		}
	}
}

func TestAll(t *testing.T) {
	allBits := []struct {
		r        bounds
		expected uint64
	}{
		{
			r:        minutes,
			expected: 0xfffffffffffffff,
		}, // 0-59: 60 ones
		{
			r:        hours,
			expected: 0xffffff,
		}, // 0-23: 24 ones
		{
			r:        dom,
			expected: 0xfffffffe,
		}, // 1-31: 31 ones, 1 zero
		{
			r:        months,
			expected: 0x1ffe,
		}, // 1-12: 12 ones, 1 zero
		{
			r:        dow,
			expected: 0x7f,
		}, // 0-6: 7 ones
	}

	for _, c := range allBits {
		actual := all(c.r) // all() adds the starBit, so compensate for that..
		if c.expected|starBit != actual {
			t.Errorf("%d-%d/%d => expected %b, got %b",
				c.r.min, c.r.max, 1, c.expected|starBit, actual)
		}
	}
}

func TestBits(t *testing.T) {
	bits := []struct {
		min, max, step uint
		expected       uint64
	}{
		{
			min:      0,
			max:      0,
			step:     1,
			expected: 0x1,
		},
		{
			min:      1,
			max:      1,
			step:     1,
			expected: 0x2,
		},
		{
			min:      1,
			max:      5,
			step:     2,
			expected: 0x2a,
		}, // 101010
		{
			min:      1,
			max:      4,
			step:     2,
			expected: 0xa,
		}, // 1010
	}

	for _, c := range bits {
		actual := getBits(c.min, c.max, c.step)
		if c.expected != actual {
			t.Errorf("%d-%d/%d => expected %b, got %b",
				c.min, c.max, c.step, c.expected, actual)
		}
	}
}

func TestParseScheduleErrors(t *testing.T) {
	var tests = []struct{ expr, err string }{
		{
			expr: "60 * * * * *",
			err:  "second field: end of range (60) above maximum (59)",
		},
		{
			expr: "* 60 24 * * *",
			err:  "minute field: end of range (60) above maximum (59)",
		},
		{
			expr: "* * * * 13 *",
			err:  "month field: end of range (13) above maximum (12)",
		},
		{
			expr: "* * * * * 8",
			err:  "day-of-week field: end of range (8) above maximum (7)",
		},
		{
			expr: "* * * * * 5-8",
			err:  "day-of-week field: end of range (8) above maximum (7)",
		},
		{
			expr: "* * * * * 7-1",
			err:  "day-of-week field: beginning of range (7) beyond end of range (1)",
		},
		{
			expr: "0 0 0 , * *",
			err:  "day-of-month field: empty list item",
		},
		{
			expr: "0 0 0 ,5 * *",
			err:  "empty list item",
		},
		{
			expr: "0 0 0 5, * *",
			err:  "empty list item",
		},
		{
			expr: "0 0 0 5,,7 * *",
			err:  "empty list item",
		},
		{
			expr: "0 0 0 *-3 * *",
			err:  "wildcard cannot be a range endpoint",
		},
		{
			expr: "0 0 0 ?-3/2 * *",
			err:  "wildcard cannot be a range endpoint",
		},
		{
			expr: "* 5 j * * *",
			err:  "hour field: failed to parse int from",
		},
		{
			expr: "@every Xm",
			err:  "failed to parse duration",
		},
		{
			expr: "@unrecognized",
			err:  "unrecognized descriptor",
		},
		{
			expr: "* * * *",
			err:  "expected 5 to 6 fields",
		},
		{
			expr: "",
			err:  "empty spec string",
		},
		{
			expr: "TZ=UTC",
			err:  "missing schedule after time zone",
		},
		{
			expr: "CRON_TZ=Asia/Tokyo",
			err:  "missing schedule after time zone",
		},
	}
	for _, c := range tests {
		actual, err := secondParser.Parse(c.expr)
		if err == nil || !strings.Contains(err.Error(), c.err) {
			t.Errorf("%s => expected %v, got %v", c.expr, c.err, err)
		}
		if actual != nil {
			t.Errorf("expected nil schedule on error, got %v", actual)
		}
	}
}

func TestWeekdaySundayAlias(t *testing.T) {
	for _, tc := range []struct{ field, equivalent string }{
		{
			field:      "7",
			equivalent: "SUN",
		},
		{
			field:      "0,7",
			equivalent: "SUN",
		},
		{
			field:      "0-7",
			equivalent: "0-6",
		},
		{
			field:      "FRI-7",
			equivalent: "FRI,SAT,SUN",
		},
		{
			field:      "1-7/2",
			equivalent: "MON,WED,FRI,SUN",
		},
		{
			field:      "6-7/2",
			equivalent: "SAT",
		},
		{
			field:      "1/2",
			equivalent: "MON,WED,FRI",
		},
		{
			field:      "*/7",
			equivalent: "SUN",
		},
		{
			field:      "7/2",
			equivalent: "SUN",
		},
	} {
		t.Run(tc.field, func(t *testing.T) {
			got, err := ParseStandard("0 0 * * " + tc.field)
			if err != nil {
				t.Fatal(err)
			}
			want, err := ParseStandard("0 0 * * " + tc.equivalent)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("weekday %q = %+v, want %+v (%s)", tc.field, got, want, tc.equivalent)
			}
		})
	}
}

func TestParseStandardFieldError(t *testing.T) {
	_, err := ParseStandard("0 bad * * *")
	if !errors.Is(err, strconv.ErrSyntax) || !strings.HasPrefix(err.Error(), "hour field:") {
		t.Fatalf("expected an hour field error wrapping strconv.ErrSyntax, got %v", err)
	}
}

func TestParseSchedule(t *testing.T) {
	tokyo, _ := time.LoadLocation("Asia/Tokyo")
	entries := []struct {
		parser   Parser
		expr     string
		expected Schedule
	}{
		{
			parser:   secondParser,
			expr:     "0 5 * * * *",
			expected: every5min(time.Local),
		},
		{
			parser:   standardParser,
			expr:     "5 * * * *",
			expected: every5min(time.Local),
		},
		{
			parser:   secondParser,
			expr:     "CRON_TZ=UTC  0 5 * * * *",
			expected: every5min(time.UTC),
		},
		{
			parser:   standardParser,
			expr:     "CRON_TZ=UTC  5 * * * *",
			expected: every5min(time.UTC),
		},
		{
			parser:   secondParser,
			expr:     "CRON_TZ=Asia/Tokyo 0 5 * * * *",
			expected: every5min(tokyo),
		},
		{
			parser:   secondParser,
			expr:     "@every 5m",
			expected: ConstantDelaySchedule{Delay: 5 * time.Minute},
		},
		{
			parser:   secondParser,
			expr:     "@midnight",
			expected: midnight(time.Local),
		},
		{
			parser:   secondParser,
			expr:     "TZ=UTC  @midnight",
			expected: midnight(time.UTC),
		},
		{
			parser:   secondParser,
			expr:     "TZ=Asia/Tokyo @midnight",
			expected: midnight(tokyo),
		},
		{
			parser:   secondParser,
			expr:     "@yearly",
			expected: annual(time.Local),
		},
		{
			parser:   secondParser,
			expr:     "@annually",
			expected: annual(time.Local),
		},
		{
			parser: secondParser,
			expr:   "* 5 * * * *",
			expected: &SpecSchedule{
				Second:   all(seconds),
				Minute:   1 << 5,
				Hour:     all(hours),
				Dom:      all(dom),
				Month:    all(months),
				Dow:      all(dow),
				Location: time.Local,
			},
		},
	}

	for _, c := range entries {
		actual, err := c.parser.Parse(c.expr)
		if err != nil {
			t.Errorf("%s => unexpected error %v", c.expr, err)
		}
		if !reflect.DeepEqual(actual, c.expected) {
			t.Errorf("%s => expected %b, got %b", c.expr, c.expected, actual)
		}
	}
}

func TestOptionalSecondSchedule(t *testing.T) {
	parser := NewParser(SecondOptional | Minute | Hour | Dom | Month | Dow | Descriptor)
	entries := []struct {
		expr     string
		expected Schedule
	}{
		{
			expr:     "0 5 * * * *",
			expected: every5min(time.Local),
		},
		{
			expr:     "5 5 * * * *",
			expected: every5min5s(time.Local),
		},
		{
			expr:     "5 * * * *",
			expected: every5min(time.Local),
		},
	}

	for _, c := range entries {
		actual, err := parser.Parse(c.expr)
		if err != nil {
			t.Errorf("%s => unexpected error %v", c.expr, err)
		}
		if !reflect.DeepEqual(actual, c.expected) {
			t.Errorf("%s => expected %b, got %b", c.expr, c.expected, actual)
		}
	}
}

func TestNormalizeFields(t *testing.T) {
	tests := []struct {
		name     string
		input    []string
		options  ParseOption
		expected []string
	}{
		{
			name:     "AllFields_NoOptional",
			input:    []string{"0", "5", "*", "*", "*", "*"},
			options:  Second | Minute | Hour | Dom | Month | Dow | Descriptor,
			expected: []string{"0", "5", "*", "*", "*", "*"},
		},
		{
			name:     "AllFields_SecondOptional_Provided",
			input:    []string{"0", "5", "*", "*", "*", "*"},
			options:  SecondOptional | Minute | Hour | Dom | Month | Dow | Descriptor,
			expected: []string{"0", "5", "*", "*", "*", "*"},
		},
		{
			name:     "AllFields_SecondOptional_NotProvided",
			input:    []string{"5", "*", "*", "*", "*"},
			options:  SecondOptional | Minute | Hour | Dom | Month | Dow | Descriptor,
			expected: []string{"0", "5", "*", "*", "*", "*"},
		},
		{
			name:     "SubsetFields_NoOptional",
			input:    []string{"5", "15", "*"},
			options:  Hour | Dom | Month,
			expected: []string{"0", "0", "5", "15", "*", "*"},
		},
		{
			name:     "SubsetFields_DowOptional_Provided",
			input:    []string{"5", "15", "*", "4"},
			options:  Hour | Dom | Month | DowOptional,
			expected: []string{"0", "0", "5", "15", "*", "4"},
		},
		{
			name:     "SubsetFields_DowOptional_NotProvided",
			input:    []string{"5", "15", "*"},
			options:  Hour | Dom | Month | DowOptional,
			expected: []string{"0", "0", "5", "15", "*", "*"},
		},
		{
			name:     "SubsetFields_SecondOptional_NotProvided",
			input:    []string{"5", "15", "*"},
			options:  SecondOptional | Hour | Dom | Month,
			expected: []string{"0", "0", "5", "15", "*", "*"},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			actual, err := normalizeFields(test.input, test.options)
			if err != nil {
				t.Errorf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(actual, test.expected) {
				t.Errorf("expected %v, got %v", test.expected, actual)
			}
		})
	}
}

func TestNormalizeFields_Errors(t *testing.T) {
	tests := []struct {
		name    string
		input   []string
		options ParseOption
		err     string
	}{
		{
			name:    "TwoOptionals",
			input:   []string{"0", "5", "*", "*", "*", "*"},
			options: SecondOptional | Minute | Hour | Dom | Month | DowOptional,
			err:     "multiple optionals may not be configured",
		},
		{
			name:    "TooManyFields",
			input:   []string{"0", "5", "*", "*"},
			options: SecondOptional | Minute | Hour,
			err:     "expected 2 to 3 fields, found 4",
		},
		{
			name:    "NoFields",
			input:   []string{},
			options: SecondOptional | Minute | Hour,
			err:     "expected 2 to 3 fields, found 0",
		},
		{
			name:    "TooFewFields",
			input:   []string{"*"},
			options: SecondOptional | Minute | Hour,
			err:     "expected 2 to 3 fields, found 1",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			actual, err := normalizeFields(test.input, test.options)
			if err == nil {
				t.Fatalf("expected error containing %q, got fields %v", test.err, actual)
			}
			if !strings.Contains(err.Error(), test.err) {
				t.Errorf("expected error %q, got %q", test.err, err.Error())
			}
		})
	}
}

func TestStandardSpecSchedule(t *testing.T) {
	entries := []struct {
		expr     string
		expected Schedule
		err      string
	}{
		{
			expr:     "5 * * * *",
			expected: every5min(time.Local),
		},
		{
			expr:     "@every 5m",
			expected: ConstantDelaySchedule{Delay: 5 * time.Minute},
		},
		{
			expr: "5 j * * *",
			err:  "failed to parse int from",
		},
		{
			expr: "* * * *",
			err:  "expected exactly 5 fields",
		},
	}

	for _, c := range entries {
		actual, err := ParseStandard(c.expr)
		if len(c.err) != 0 && (err == nil || !strings.Contains(err.Error(), c.err)) {
			t.Errorf("%s => expected %v, got %v", c.expr, c.err, err)
		}
		if len(c.err) == 0 && err != nil {
			t.Errorf("%s => unexpected error %v", c.expr, err)
		}
		if !reflect.DeepEqual(actual, c.expected) {
			t.Errorf("%s => expected %b, got %b", c.expr, c.expected, actual)
		}
	}
}

func TestNoDescriptorParser(t *testing.T) {
	parser := NewParser(Minute | Hour)
	_, err := parser.Parse("@every 1m")
	if err == nil {
		t.Error("expected an error, got none")
	}
}

func every5min(loc *time.Location) *SpecSchedule {
	return &SpecSchedule{
		Second:   1 << 0,
		Minute:   1 << 5,
		Hour:     all(hours),
		Dom:      all(dom),
		Month:    all(months),
		Dow:      all(dow),
		Location: loc,
	}
}

func every5min5s(loc *time.Location) *SpecSchedule {
	return &SpecSchedule{
		Second:   1 << 5,
		Minute:   1 << 5,
		Hour:     all(hours),
		Dom:      all(dom),
		Month:    all(months),
		Dow:      all(dow),
		Location: loc,
	}
}

func midnight(loc *time.Location) *SpecSchedule {
	return &SpecSchedule{
		Second:   1,
		Minute:   1,
		Hour:     1,
		Dom:      all(dom),
		Month:    all(months),
		Dow:      all(dow),
		Location: loc,
	}
}

func annual(loc *time.Location) *SpecSchedule {
	return &SpecSchedule{
		Second:   1 << seconds.min,
		Minute:   1 << minutes.min,
		Hour:     1 << hours.min,
		Dom:      1 << dom.min,
		Month:    1 << months.min,
		Dow:      all(dow),
		Location: loc,
	}
}
