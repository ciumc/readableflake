// v1/readableflake_test.go
package readableflake

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	sonyflake "github.com/sony/sonyflake"
)

func TestFormatConstants(t *testing.T) {
	if FormatYear != 0 {
		t.Fatal("FormatYear should be 0")
	}
	if FormatYearMonth != 1 {
		t.Fatal("FormatYearMonth should be 1")
	}
	if FormatYearMonthDay != 2 {
		t.Fatal("FormatYearMonthDay should be 2")
	}
	if FormatYearMonthDayHour != 3 {
		t.Fatal("FormatYearMonthDayHour should be 3")
	}
	if FormatYearMonthDayHourMinute != 4 {
		t.Fatal("FormatYearMonthDayHourMinute should be 4")
	}
	if FormatYearMonthDayHourMinuteSecond != 5 {
		t.Fatal("FormatYearMonthDayHourMinuteSecond should be 5")
	}
}

func TestWrap(t *testing.T) {
	settings := sonyflake.Settings{
		StartTime:      time.Date(2014, 9, 1, 0, 0, 0, 0, time.UTC),
		MachineID:      func() (uint16, error) { return 1, nil },
		CheckMachineID: func(id uint16) bool { return id == 1 },
	}

	rf, err := Wrap(settings)
	if err != nil {
		t.Fatalf("Wrap() failed: %v", err)
	}

	rawID, err := rf.NextID()
	if err != nil {
		t.Fatalf("NextID() failed: %v", err)
	}

	readable := rf.ToReadableID(rawID, FormatYearMonthDay)
	restored, err := rf.FromReadableID(readable)
	if err != nil {
		t.Fatalf("FromReadableID() failed: %v", err)
	}
	if restored != rawID {
		t.Fatalf("restored mismatch: got %d, expected %d", restored, rawID)
	}
}

func TestWrapWithZeroSettings(t *testing.T) {
	// 测试零值 settings，使用默认值
	rf, err := Wrap(sonyflake.Settings{})
	if err != nil {
		t.Fatalf("Wrap() with zero settings failed: %v", err)
	}

	rawID, err := rf.NextID()
	if err != nil {
		t.Fatalf("NextID() failed: %v", err)
	}

	readable := rf.ToReadableID(rawID, FormatYearMonthDay)
	restored, err := rf.FromReadableID(readable)
	if err != nil {
		t.Fatalf("FromReadableID() failed: %v", err)
	}
	if restored != rawID {
		t.Fatalf("restored mismatch: got %d, expected %d", restored, rawID)
	}
}

func TestToReadableIDFormats(t *testing.T) {
	settings := sonyflake.Settings{
		StartTime:      time.Date(2014, 9, 1, 0, 0, 0, 0, time.UTC),
		MachineID:      func() (uint16, error) { return 1, nil },
		CheckMachineID: func(id uint16) bool { return id == 1 },
	}

	rf, err := Wrap(settings)
	if err != nil {
		t.Fatalf("Wrap() failed: %v", err)
	}

	rawID, err := rf.NextID()
	if err != nil {
		t.Fatalf("NextID() failed: %v", err)
	}

	// 使用 ElapsedTime 计算绝对 UTC 时间，然后转换为本地时区
	elapsed := sonyflake.ElapsedTime(rawID)
	testTimeUTC := defaultStartTime.Add(elapsed)
	testTimeLocal := testTimeUTC.Local()

	tests := []struct {
		format     Format
		timePrefix string
	}{
		{FormatYear, testTimeLocal.Format("2006")},
		{FormatYearMonth, testTimeLocal.Format("200601")},
		{FormatYearMonthDay, testTimeLocal.Format("20060102")},
		{FormatYearMonthDayHour, testTimeLocal.Format("2006010215")},
		{FormatYearMonthDayHourMinute, testTimeLocal.Format("200601021504")},
		{FormatYearMonthDayHourMinuteSecond, testTimeLocal.Format("20060102150405")},
	}

	for _, tt := range tests {
		readableID := rf.ToReadableID(rawID, tt.format)

		if !strings.HasPrefix(readableID, tt.timePrefix) {
			t.Fatalf("format %d: prefix mismatch, got %s, expected prefix %s",
				tt.format, readableID[:len(tt.timePrefix)], tt.timePrefix)
		}

		restored, err := rf.FromReadableID(readableID)
		if err != nil {
			t.Fatalf("FromReadableID() failed for format %d: %v", tt.format, err)
		}
		if restored != rawID {
			t.Fatalf("format %d: restored mismatch, got %d, expected %d",
				tt.format, restored, rawID)
		}
	}
}

func TestReadableIDSorting(t *testing.T) {
	settings := sonyflake.Settings{
		StartTime: time.Date(2014, 9, 1, 0, 0, 0, 0, time.UTC),
		MachineID: func() (uint16, error) { return 1, nil },
	}

	rf, err := Wrap(settings)
	if err != nil {
		t.Fatalf("Wrap() failed: %v", err)
	}

	for _, format := range []Format{
		FormatYear,
		FormatYearMonth,
		FormatYearMonthDay,
		FormatYearMonthDayHour,
		FormatYearMonthDayHourMinute,
		FormatYearMonthDayHourMinuteSecond,
	} {
		ids := make([]string, 50)
		for i := 0; i < 50; i++ {
			rawID, _ := rf.NextID()
			ids[i] = rf.ToReadableID(rawID, format)
		}

		for i := 1; i < len(ids); i++ {
			if ids[i-1] > ids[i] {
				t.Fatalf("format %d: string sort failed at index %d: %s > %s",
					format, i, ids[i-1], ids[i])
			}
		}

		nums := make([]uint64, 50)
		for i, id := range ids {
			n, _ := strconv.ParseUint(id, 10, 64)
			nums[i] = n
		}
		for i := 1; i < len(nums); i++ {
			if nums[i-1] > nums[i] {
				t.Fatalf("format %d: numeric sort failed at index %d", format, i)
			}
		}
	}
}

func TestInvalidFormat(t *testing.T) {
	settings := sonyflake.Settings{
		StartTime: time.Date(2014, 9, 1, 0, 0, 0, 0, time.UTC),
		MachineID: func() (uint16, error) { return 1, nil },
	}
	rf, _ := Wrap(settings)
	id, _ := rf.NextID()

	// 测试无效 format 值（应该使用默认格式）
	invalidFormats := []Format{-1, 6, 100}
	for _, f := range invalidFormats {
		readable := rf.ToReadableID(id, f)
		// 无效格式应该回退到默认格式
		if len(readable) < 8 {
			t.Fatalf("invalid format %d produced too short ID", f)
		}
	}
}

func TestInvalidReadableID(t *testing.T) {
	settings := sonyflake.Settings{
		StartTime: time.Date(2014, 9, 1, 0, 0, 0, 0, time.UTC),
		MachineID: func() (uint16, error) { return 1, nil },
	}
	rf, _ := Wrap(settings)

	// 测试过短的 ID
	_, err := rf.FromReadableID("123")
	if err != ErrInvalidReadableIDFormat {
		t.Fatalf("expected ErrInvalidReadableIDFormat for short ID, got %v", err)
	}

	// 测试无效字符
	_, err = rf.FromReadableID("abcd12345678")
	if err != ErrInvalidReadableIDFormat {
		t.Fatalf("expected ErrInvalidReadableIDFormat for invalid chars, got %v", err)
	}
}

func TestInvalidDate(t *testing.T) {
	settings := sonyflake.Settings{
		StartTime: time.Date(2014, 9, 1, 0, 0, 0, 0, time.UTC),
		MachineID: func() (uint16, error) { return 1, nil },
	}
	rf, _ := Wrap(settings)

	// 测试无效日期（2月30日）
	invalidIDs := []string{
		"2025023012345678", // 2月30日不存在
		"2025130112345678", // 13月不存在
		"2025013212345678", // 32日不存在
	}

	for _, id := range invalidIDs {
		_, err := rf.FromReadableID(id)
		if err == nil {
			t.Fatalf("expected error for invalid date %s, got nil", id)
		}
	}
}

func TestYearBoundary(t *testing.T) {
	settings := sonyflake.Settings{
		StartTime: time.Date(2014, 9, 1, 0, 0, 0, 0, time.UTC),
		MachineID: func() (uint16, error) { return 1, nil },
	}
	rf, _ := Wrap(settings)

	// 测试年份边界值
	invalidYears := []string{
		"1969010112345678",  // 小于 minYear
		"10000010112345678", // 大于 maxYear
	}

	for _, id := range invalidYears {
		_, err := rf.FromReadableID(id)
		if err == nil {
			t.Fatalf("expected error for invalid year in %s, got nil", id)
		}
	}
}

func TestErrorMessages(t *testing.T) {
	settings := sonyflake.Settings{
		StartTime: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
		MachineID: func() (uint16, error) { return 1, nil },
	}
	rf, _ := Wrap(settings)

	// 验证错误信息包含上下文
	_, err := rf.FromReadableID("xyz")
	if err == nil {
		t.Fatal("expected error for invalid ID")
	}
	// 错误应该包含原始错误信息
	if !strings.Contains(err.Error(), "invalid readable ID format") {
		t.Fatalf("error message should contain context: %v", err)
	}
}

func BenchmarkToReadableID(b *testing.B) {
	settings := sonyflake.Settings{
		StartTime: time.Date(2014, 9, 1, 0, 0, 0, 0, time.UTC),
		MachineID: func() (uint16, error) { return 1, nil },
	}
	rf, _ := Wrap(settings)
	id, _ := rf.NextID()

	for _, format := range []Format{FormatYear, FormatYearMonthDay} {
		b.Run(fmt.Sprintf("Format%d", format), func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				_ = rf.ToReadableID(id, format)
			}
		})
	}
}

func BenchmarkFromReadableID(b *testing.B) {
	settings := sonyflake.Settings{
		StartTime: time.Date(2014, 9, 1, 0, 0, 0, 0, time.UTC),
		MachineID: func() (uint16, error) { return 1, nil },
	}
	rf, _ := Wrap(settings)
	id, _ := rf.NextID()

	for _, format := range []Format{FormatYear, FormatYearMonthDay} {
		readableID := rf.ToReadableID(id, format)
		b.Run(fmt.Sprintf("Format%d", format), func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				_, _ = rf.FromReadableID(readableID)
			}
		})
	}
}

// 覆盖率补充测试 - isValidTimePrefix 分支覆盖
func TestIsValidTimePrefixBranches(t *testing.T) {
	settings := sonyflake.Settings{
		StartTime: time.Date(2014, 9, 1, 0, 0, 0, 0, time.UTC),
		MachineID: func() (uint16, error) { return 1, nil },
	}
	rf, _ := Wrap(settings)

	// 先生成一个正确的ID来获取正确的格式长度
	rawID, _ := rf.NextID()

	// FormatYearMonth - 无效月份字符
	t.Run("YearMonthInvalidMonthChar", func(t *testing.T) {
		validID := rf.ToReadableID(rawID, FormatYearMonth)
		// 替换月份部分为无效字符，保持正确长度
		invalidID := validID[:4] + "ab" + validID[6:]
		_, err := rf.FromReadableID(invalidID)
		if err == nil {
			t.Fatal("expected error for invalid month chars")
		}
	})

	// FormatYearMonthDay - 无效日期字符
	t.Run("YearMonthDayInvalidDayChar", func(t *testing.T) {
		validID := rf.ToReadableID(rawID, FormatYearMonthDay)
		// 替换日期部分为无效字符，保持正确长度
		invalidID := validID[:6] + "ab" + validID[8:]
		_, err := rf.FromReadableID(invalidID)
		if err == nil {
			t.Fatal("expected error for invalid day chars")
		}
	})

	// FormatYearMonthDay - 日期验证失败（testDate 不匹配）
	t.Run("YearMonthDayInvalidDate", func(t *testing.T) {
		validID := rf.ToReadableID(rawID, FormatYearMonthDay)
		// 替换为2月30日（不存在）
		invalidID := "20250230" + validID[8:]
		_, err := rf.FromReadableID(invalidID)
		if err == nil {
			t.Fatal("expected error for Feb 30")
		}
	})

	// FormatYearMonthDayHour - 无效小时
	t.Run("YearMonthDayHourInvalidHour", func(t *testing.T) {
		validID := rf.ToReadableID(rawID, FormatYearMonthDayHour)
		// 替换小时为24（无效）
		invalidID := validID[:8] + "24" + validID[10:]
		_, err := rf.FromReadableID(invalidID)
		if err == nil {
			t.Fatal("expected error for hour 24")
		}
	})

	// FormatYearMonthDayHourMinute - 无效分钟
	t.Run("YearMonthDayHourMinuteInvalidMinute", func(t *testing.T) {
		validID := rf.ToReadableID(rawID, FormatYearMonthDayHourMinute)
		// 替换分钟为60（无效）
		invalidID := validID[:10] + "60" + validID[12:]
		_, err := rf.FromReadableID(invalidID)
		if err == nil {
			t.Fatal("expected error for minute 60")
		}
	})

	// FormatYearMonthDayHourMinuteSecond - 无效秒
	t.Run("YearMonthDayHourMinuteSecondInvalidSecond", func(t *testing.T) {
		validID := rf.ToReadableID(rawID, FormatYearMonthDayHourMinuteSecond)
		// 替换秒为60（无效）
		invalidID := validID[:12] + "60" + validID[14:]
		_, err := rf.FromReadableID(invalidID)
		if err == nil {
			t.Fatal("expected error for second 60")
		}
	})
}

// 覆盖率补充测试 - parseTimePrefix 分支覆盖
func TestParseTimePrefixBranches(t *testing.T) {
	settings := sonyflake.Settings{
		StartTime: time.Date(2014, 9, 1, 0, 0, 0, 0, time.UTC),
		MachineID: func() (uint16, error) { return 1, nil },
	}
	rf, _ := Wrap(settings)

	// 无效年份（非数字）
	t.Run("InvalidYearFormat", func(t *testing.T) {
		_, err := rf.FromReadableID("abcd010112345678")
		if err == nil {
			t.Fatal("expected error for non-digit year")
		}
	})

	// 年份超出范围
	t.Run("YearOutOfRange", func(t *testing.T) {
		_, err := rf.FromReadableID("0001010112345678") // year 0001 < minYear
		if err == nil {
			t.Fatal("expected error for year out of range")
		}
	})

	// 时间前缀长度不足
	t.Run("ShortPrefix", func(t *testing.T) {
		_, err := rf.FromReadableID("202") // only 3 chars
		if err == nil {
			t.Fatal("expected error for short prefix")
		}
	})

	// FormatYearMonth - 长度不足
	t.Run("YearMonthShortPrefix", func(t *testing.T) {
		_, err := rf.FromReadableID("2025012345678") // only 5 chars before compressed
		if err == nil {
			t.Fatal("expected error for short month prefix")
		}
	})

	// FormatYearMonthDay - 长度不足
	t.Run("YearMonthDayShortPrefix", func(t *testing.T) {
		_, err := rf.FromReadableID("202501012345678") // only 7 chars before compressed
		if err == nil {
			t.Fatal("expected error for short day prefix")
		}
	})

	// FormatYearMonthDayHour - 长度不足
	t.Run("YearMonthDayHourShortPrefix", func(t *testing.T) {
		_, err := rf.FromReadableID("2025010100123456789") // only 9 chars before compressed
		if err == nil {
			t.Fatal("expected error for short hour prefix")
		}
	})

	// FormatYearMonthDayHourMinute - 长度不足
	t.Run("YearMonthDayHourMinuteShortPrefix", func(t *testing.T) {
		_, err := rf.FromReadableID("2025010100001234567890") // only 11 chars before compressed
		if err == nil {
			t.Fatal("expected error for short minute prefix")
		}
	})

	// FormatYearMonthDayHourMinuteSecond - 长度不足
	t.Run("YearMonthDayHourMinuteSecondShortPrefix", func(t *testing.T) {
		_, err := rf.FromReadableID("20250101000000123456789012") // only 13 chars before compressed
		if err == nil {
			t.Fatal("expected error for short second prefix")
		}
	})
}

// 覆盖率补充测试 - formatCompressed 分支覆盖
func TestFormatCompressedBranches(t *testing.T) {
	settings := sonyflake.Settings{
		StartTime: time.Date(2014, 9, 1, 0, 0, 0, 0, time.UTC),
		MachineID: func() (uint16, error) { return 1, nil },
	}
	rf, _ := Wrap(settings)

	// 测试不需要 padding 的压缩值
	id, _ := rf.NextID()
	readable := rf.ToReadableID(id, FormatYearMonthDay)
	// 确保转换正常工作
	restored, err := rf.FromReadableID(readable)
	if err != nil {
		t.Fatalf("failed to restore ID: %v", err)
	}
	if restored != id {
		t.Fatalf("restored mismatch: got %d, expected %d", restored, id)
	}
}

// 覆盖率补充测试 - FromReadableID 时间范围验证
func TestFromReadableIDTimeOutOfRange(t *testing.T) {
	settings := sonyflake.Settings{
		StartTime: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
		MachineID: func() (uint16, error) { return 1, nil },
	}
	rf, _ := Wrap(settings)

	// 生成一个正确的ID，然后修改时间前缀使其在 startTime 之前
	rawID, _ := rf.NextID()
	validID := rf.ToReadableID(rawID, FormatYearMonthDay)
	// 替换时间前缀为 startTime 之前的日期（保持正确长度）
	invalidID := "20240101" + validID[8:]
	_, err := rf.FromReadableID(invalidID)
	if err == nil {
		t.Fatal("expected error for time before startTime")
	}
	if err != ErrTimeOutOfRange {
		t.Fatalf("expected ErrTimeOutOfRange, got: %v", err)
	}
}
