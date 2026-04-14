// v2/readableflake.go
package readableflake

import (
	"errors"
	"fmt"
	"math/bits"
	"strconv"
	"time"

	"github.com/sony/sonyflake/v2"
)

// 错误定义
var (
	// ErrInvalidReadableIDFormat 可读 ID 格式无效（长度不足、包含非法字符等）
	ErrInvalidReadableIDFormat = errors.New("readableflake: invalid readable ID format")
	// ErrInvalidDate 可读 ID 中的日期无效（如 2月30日）
	ErrInvalidDate = errors.New("readableflake: invalid date in readable ID")
	// ErrTimeOutOfRange 可读 ID 表示的时间超出有效范围（早于 startTime）
	ErrTimeOutOfRange = errors.New("readableflake: time out of valid range")
)

// 常量定义
const (
	minReadableIDLength = 4    // 可读 ID 最小长度（年份 4 位）
	minYear             = 1970 // 最小有效年份（Unix epoch）
	maxYear             = 9999 // 最大有效年份
)

// Format 定义可读 ID 的时间精度格式
type Format int

const (
	FormatYear                         Format = iota // 年可读 (YYYY)
	FormatYearMonth                                  // 年月可读 (YYYYMM)
	FormatYearMonthDay                               // 年月日可读 (YYYYMMDD)
	FormatYearMonthDayHour                           // 年月日小时可读 (YYYYMMDDHH)
	FormatYearMonthDayHourMinute                     // 年月日小时分钟可读 (YYYYMMDDHHmm)
	FormatYearMonthDayHourMinuteSecond               // 年月日小时分钟秒可读 (YYYYMMDDHHmmSS)
)

// maxFormat 最大格式值，用于边界检查
const maxFormat = FormatYearMonthDayHourMinuteSecond

// formatTemplates 时间格式模板映射，对应 Go 标准库 time.Format 格式
var formatTemplates = map[Format]string{
	FormatYear:                         "2006",
	FormatYearMonth:                    "200601",
	FormatYearMonthDay:                 "20060102",
	FormatYearMonthDayHour:             "2006010215",
	FormatYearMonthDayHourMinute:       "200601021504",
	FormatYearMonthDayHourMinuteSecond: "20060102150405",
}

// 默认配置参数（与 sonyflake v2 默认值一致）
const (
	defaultTimeUnit    = 10 * time.Millisecond // 默认时间单位
	defaultBitsSeq     = 8                     // 默认序列号位数
	defaultBitsMachine = 16                    // 默认机器 ID 位数
)

// 预定义 padding 字符串
// 压缩值最大约 64 位，十进制表示最多 21 位；25 位提供安全余量
const paddingZeros = "0000000000000000000000000"

// 默认开始时间（与 sonyflake v2 默认值一致）
// Sonyflake v2 使用 2025-01-01 作为默认 epoch
var defaultStartTime = time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)

// ReadableFlake 包装 sonyflake，提供可读 ID 格式转换
// 可读 ID 格式：时间前缀（YYYYMMDD...）+ 压缩值（machineID + sequence + offset）
type ReadableFlake struct {
	*sonyflake.Sonyflake               // 嵌入 sonyflake，继承 NextID、ToTime、Compose 等方法
	startTime            time.Time     // 起始时间，用于计算时间偏移
	timeUnit             time.Duration // 时间单位，默认 10ms
	bitsSeq              int           // 序列号位数
	bitsMachine          int           // 机器 ID 位数
	seqMask              int64         // 序列号掩码，用于位运算
	machineMask          int64         // 机器 ID 掩码，用于位运算
	decimalDigits        [6]int        // 各格式对应的压缩值十进制位数，预计算
}

// Wrap 创建 ReadableFlake 实例
// settings: sonyflake v2 配置，支持自定义 TimeUnit、BitsSequence、BitsMachineID
func Wrap(settings sonyflake.Settings) (*ReadableFlake, error) {
	sf, err := sonyflake.New(settings)
	if err != nil {
		return nil, fmt.Errorf("failed to create sonyflake: %w", err)
	}

	startTime := settings.StartTime
	if startTime.IsZero() {
		startTime = defaultStartTime
	}

	timeUnit := settings.TimeUnit
	if timeUnit == 0 {
		timeUnit = defaultTimeUnit
	}

	bitsSeq := settings.BitsSequence
	if bitsSeq == 0 {
		bitsSeq = defaultBitsSeq
	}

	bitsMachine := settings.BitsMachineID
	if bitsMachine == 0 {
		bitsMachine = defaultBitsMachine
	}

	seqMask := int64((1 << bitsSeq) - 1)
	machineMask := int64((1 << bitsMachine) - 1)

	rf := &ReadableFlake{
		Sonyflake:   sf,
		startTime:   startTime,
		timeUnit:    timeUnit,
		bitsSeq:     bitsSeq,
		bitsMachine: bitsMachine,
		seqMask:     seqMask,
		machineMask: machineMask,
	}

	// 预计算每个 format 的 decimalDigits
	for format := FormatYear; format <= maxFormat; format++ {
		rf.decimalDigits[format] = rf.calcDecimalDigits(format)
	}

	return rf, nil
}

// ToReadableID 将原始 sonyflake ID 转换为可读格式
// id: 原始 sonyflake ID（64 位）
// format: 时间精度格式，无效时回退到 FormatYearMonthDay
// 返回：可读 ID 字符串，格式为 时间前缀 + 压缩值
func (r *ReadableFlake) ToReadableID(id int64, format Format) string {
	if format < FormatYear || format > maxFormat {
		format = FormatYearMonthDay
	}

	// 使用 Sonyflake 的 ToTime 获取 UTC 时间（内部时间处理统一遵循 Sonyflake）
	absoluteTimeUTC := r.ToTime(id)

	// 转换为系统时区，提高可读性
	localTime := absoluteTimeUTC.Local()
	timePrefix := localTime.Format(formatTemplates[format])

	offsetStart := r.getOffsetStart(localTime, format)
	offsetUnits := int64(localTime.Sub(offsetStart) / r.timeUnit)

	machineID := id & r.machineMask
	sequence := (id >> r.bitsMachine) & r.seqMask

	compressed := (offsetUnits << (r.bitsMachine + r.bitsSeq)) | (machineID << r.bitsSeq) | sequence
	compressedStr := r.formatCompressed(compressed, format)

	return timePrefix + compressedStr
}

// FromReadableID 将可读 ID 解析回原始 sonyflake ID
// readableID: 可读 ID 字符串
// 返回：原始 sonyflake ID，或错误
func (r *ReadableFlake) FromReadableID(readableID string) (int64, error) {
	if len(readableID) < minReadableIDLength {
		return 0, ErrInvalidReadableIDFormat
	}

	format, timePrefixLen, err := r.inferFormat(readableID)
	if err != nil {
		return 0, err
	}

	timeStr := readableID[:timePrefixLen]
	compressedStr := readableID[timePrefixLen:]

	localTimePrefix, err := r.parseTimePrefix(timeStr, format)
	if err != nil {
		return 0, fmt.Errorf("failed to parse time prefix: %w", err)
	}

	compressed, err := strconv.ParseInt(compressedStr, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("failed to parse compressed value: %w", ErrInvalidReadableIDFormat)
	}

	sequence := int(compressed & r.seqMask)
	machineID := int((compressed >> r.bitsSeq) & r.machineMask)
	offsetUnits := compressed >> (r.bitsSeq + r.bitsMachine)

	offsetStart := r.getOffsetStart(localTimePrefix, format)
	localTime := offsetStart.Add(time.Duration(offsetUnits) * r.timeUnit)

	if localTime.Before(r.startTime) {
		return 0, ErrTimeOutOfRange
	}

	// 直接传给 Sonyflake Compose（内部会调用 .UTC()）
	rawID, err := r.Compose(localTime, sequence, machineID)
	if err != nil {
		return 0, fmt.Errorf("failed to compose ID: %w", err)
	}

	return rawID, nil
}

// getOffsetStart 获取给定格式的时间偏移起始点
// 用于计算在该精度格式下的时间偏移量
func (r *ReadableFlake) getOffsetStart(t time.Time, format Format) time.Time {
	loc := t.Location()
	switch format {
	case FormatYear:
		return time.Date(t.Year(), 1, 1, 0, 0, 0, 0, loc)
	case FormatYearMonth:
		return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, loc)
	case FormatYearMonthDay:
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc)
	case FormatYearMonthDayHour:
		return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), 0, 0, 0, loc)
	case FormatYearMonthDayHourMinute:
		return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), 0, 0, loc)
	case FormatYearMonthDayHourMinuteSecond:
		return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), 0, loc)
	default:
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc)
	}
}

// formatCompressed 格式化压缩值为固定长度字符串
// 使用预计算的字段位数，不足时左侧补零
func (r *ReadableFlake) formatCompressed(compressed int64, format Format) string {
	digits := r.decimalDigits[format]
	str := strconv.FormatInt(compressed, 10)
	padLen := digits - len(str)
	if padLen <= 0 {
		return str
	}
	return paddingZeros[:padLen] + str
}

// calcDecimalDigits 计算给定格式压缩值的十进制位数
// 基于 offset 最大值 + machineID + sequence 的总位数
func (r *ReadableFlake) calcDecimalDigits(format Format) int {
	maxOffset := r.getMaxOffset(format)
	// 每 3 位二进制约等于 1 位十进制（因为 log10(2) ≈ 0.33）
	offsetBits := bits.Len64(uint64(maxOffset))
	totalBits := offsetBits + r.bitsMachine + r.bitsSeq
	return (totalBits + 3) / 3
}

// getMaxOffset 获取给定格式的最大时间偏移量（以 timeUnit 为单位）
// FormatYear: 366 天, FormatYearMonth: 31 天, FormatYearMonthDay: 1 天, etc.
func (r *ReadableFlake) getMaxOffset(format Format) int64 {
	switch format {
	case FormatYear:
		return int64(time.Duration(366*24*time.Hour) / r.timeUnit)
	case FormatYearMonth:
		return int64(time.Duration(31*24*time.Hour) / r.timeUnit)
	case FormatYearMonthDay:
		return int64(time.Duration(24*time.Hour) / r.timeUnit)
	case FormatYearMonthDayHour:
		return int64(time.Hour / r.timeUnit)
	case FormatYearMonthDayHourMinute:
		return int64(time.Minute / r.timeUnit)
	case FormatYearMonthDayHourMinuteSecond:
		return int64(time.Second / r.timeUnit)
	default:
		return int64(time.Duration(24*time.Hour) / r.timeUnit)
	}
}

// inferFormat 从可读 ID 字符串推断格式类型
// 根据字符串长度和时间前缀有效性确定格式
func (r *ReadableFlake) inferFormat(s string) (Format, int, error) {
	compressedLens := []struct {
		expectedCompressedLen int
		format                Format
		prefixLen             int
	}{
		{r.decimalDigits[FormatYearMonthDayHourMinuteSecond], FormatYearMonthDayHourMinuteSecond, 14},
		{r.decimalDigits[FormatYearMonthDayHourMinute], FormatYearMonthDayHourMinute, 12},
		{r.decimalDigits[FormatYearMonthDayHour], FormatYearMonthDayHour, 10},
		{r.decimalDigits[FormatYearMonthDay], FormatYearMonthDay, 8},
		{r.decimalDigits[FormatYearMonth], FormatYearMonth, 6},
		{r.decimalDigits[FormatYear], FormatYear, 4},
	}

	actualLen := len(s)

	for _, c := range compressedLens {
		actualCompressedLen := actualLen - c.prefixLen
		if actualCompressedLen == c.expectedCompressedLen {
			if c.prefixLen <= actualLen {
				timePrefix := s[:c.prefixLen]
				if r.isValidTimePrefix(timePrefix, c.format) {
					compressedStr := s[c.prefixLen:]
					compressed, err := strconv.ParseInt(compressedStr, 10, 64)
					if err == nil {
						offsetUnits := compressed >> (r.bitsSeq + r.bitsMachine)
						maxOffset := r.getMaxOffset(c.format)
						if offsetUnits <= maxOffset {
							return c.format, c.prefixLen, nil
						}
					}
				}
			}
		}
	}

	return FormatYearMonthDay, 8, ErrInvalidReadableIDFormat
}

// isValidTimePrefix 验证时间前缀字符串的有效性
// 根据格式检查年份、月份、日期、时间等是否合法
func (r *ReadableFlake) isValidTimePrefix(s string, format Format) bool {
	if len(s) < 4 {
		return false
	}

	year, err := strconv.Atoi(s[:4])
	if err != nil || year < minYear || year > maxYear {
		return false
	}

	switch format {
	case FormatYear:
		return true
	case FormatYearMonth:
		if len(s) < 6 {
			return false
		}
		month, err := strconv.Atoi(s[4:6])
		return err == nil && month >= 1 && month <= 12
	case FormatYearMonthDay:
		if len(s) < 8 {
			return false
		}
		month, err := strconv.Atoi(s[4:6])
		if err != nil || month < 1 || month > 12 {
			return false
		}
		day, err := strconv.Atoi(s[6:8])
		if err != nil || day < 1 || day > 31 {
			return false
		}
		testDate := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
		return testDate.Year() == year && testDate.Month() == time.Month(month) && testDate.Day() == day
	case FormatYearMonthDayHour:
		if len(s) < 10 {
			return false
		}
		month, err := strconv.Atoi(s[4:6])
		if err != nil || month < 1 || month > 12 {
			return false
		}
		day, err := strconv.Atoi(s[6:8])
		if err != nil || day < 1 || day > 31 {
			return false
		}
		testDate := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
		if testDate.Year() != year || testDate.Month() != time.Month(month) || testDate.Day() != day {
			return false
		}
		hour, err := strconv.Atoi(s[8:10])
		return err == nil && hour >= 0 && hour <= 23
	case FormatYearMonthDayHourMinute:
		if len(s) < 12 {
			return false
		}
		month, err := strconv.Atoi(s[4:6])
		if err != nil || month < 1 || month > 12 {
			return false
		}
		day, err := strconv.Atoi(s[6:8])
		if err != nil || day < 1 || day > 31 {
			return false
		}
		testDate := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
		if testDate.Year() != year || testDate.Month() != time.Month(month) || testDate.Day() != day {
			return false
		}
		hour, err := strconv.Atoi(s[8:10])
		if err != nil || hour < 0 || hour > 23 {
			return false
		}
		minute, err := strconv.Atoi(s[10:12])
		return err == nil && minute >= 0 && minute <= 59
	case FormatYearMonthDayHourMinuteSecond:
		if len(s) < 14 {
			return false
		}
		month, err := strconv.Atoi(s[4:6])
		if err != nil || month < 1 || month > 12 {
			return false
		}
		day, err := strconv.Atoi(s[6:8])
		if err != nil || day < 1 || day > 31 {
			return false
		}
		testDate := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
		if testDate.Year() != year || testDate.Month() != time.Month(month) || testDate.Day() != day {
			return false
		}
		hour, err := strconv.Atoi(s[8:10])
		if err != nil || hour < 0 || hour > 23 {
			return false
		}
		minute, err := strconv.Atoi(s[10:12])
		if err != nil || minute < 0 || minute > 59 {
			return false
		}
		second, err := strconv.Atoi(s[12:14])
		return err == nil && second >= 0 && second <= 59
	}
	return false
}

// parseTimePrefix 解析时间前缀字符串为 time.Time
// 使用系统本地时区（time.Local）
func (r *ReadableFlake) parseTimePrefix(s string, format Format) (time.Time, error) {
	if len(s) < 4 {
		return time.Time{}, ErrInvalidDate
	}

	year, err := strconv.Atoi(s[:4])
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid year: %w", ErrInvalidDate)
	}
	if year < minYear || year > maxYear {
		return time.Time{}, ErrInvalidDate
	}

	month := 1
	day := 1
	hour := 0
	minute := 0
	second := 0

	switch format {
	case FormatYear:
	case FormatYearMonth:
		if len(s) < 6 {
			return time.Time{}, ErrInvalidDate
		}
		month, err = strconv.Atoi(s[4:6])
		if err != nil {
			return time.Time{}, fmt.Errorf("invalid month: %w", ErrInvalidDate)
		}
	case FormatYearMonthDay:
		if len(s) < 8 {
			return time.Time{}, ErrInvalidDate
		}
		month, err = strconv.Atoi(s[4:6])
		if err != nil {
			return time.Time{}, fmt.Errorf("invalid month: %w", ErrInvalidDate)
		}
		day, err = strconv.Atoi(s[6:8])
		if err != nil {
			return time.Time{}, fmt.Errorf("invalid day: %w", ErrInvalidDate)
		}
	case FormatYearMonthDayHour:
		if len(s) < 10 {
			return time.Time{}, ErrInvalidDate
		}
		month, err = strconv.Atoi(s[4:6])
		if err != nil {
			return time.Time{}, fmt.Errorf("invalid month: %w", ErrInvalidDate)
		}
		day, err = strconv.Atoi(s[6:8])
		if err != nil {
			return time.Time{}, fmt.Errorf("invalid day: %w", ErrInvalidDate)
		}
		hour, err = strconv.Atoi(s[8:10])
		if err != nil {
			return time.Time{}, fmt.Errorf("invalid hour: %w", ErrInvalidDate)
		}
	case FormatYearMonthDayHourMinute:
		if len(s) < 12 {
			return time.Time{}, ErrInvalidDate
		}
		month, err = strconv.Atoi(s[4:6])
		if err != nil {
			return time.Time{}, fmt.Errorf("invalid month: %w", ErrInvalidDate)
		}
		day, err = strconv.Atoi(s[6:8])
		if err != nil {
			return time.Time{}, fmt.Errorf("invalid day: %w", ErrInvalidDate)
		}
		hour, err = strconv.Atoi(s[8:10])
		if err != nil {
			return time.Time{}, fmt.Errorf("invalid hour: %w", ErrInvalidDate)
		}
		minute, err = strconv.Atoi(s[10:12])
		if err != nil {
			return time.Time{}, fmt.Errorf("invalid minute: %w", ErrInvalidDate)
		}
	case FormatYearMonthDayHourMinuteSecond:
		if len(s) < 14 {
			return time.Time{}, ErrInvalidDate
		}
		month, err = strconv.Atoi(s[4:6])
		if err != nil {
			return time.Time{}, fmt.Errorf("invalid month: %w", ErrInvalidDate)
		}
		day, err = strconv.Atoi(s[6:8])
		if err != nil {
			return time.Time{}, fmt.Errorf("invalid day: %w", ErrInvalidDate)
		}
		hour, err = strconv.Atoi(s[8:10])
		if err != nil {
			return time.Time{}, fmt.Errorf("invalid hour: %w", ErrInvalidDate)
		}
		minute, err = strconv.Atoi(s[10:12])
		if err != nil {
			return time.Time{}, fmt.Errorf("invalid minute: %w", ErrInvalidDate)
		}
		second, err = strconv.Atoi(s[12:14])
		if err != nil {
			return time.Time{}, fmt.Errorf("invalid second: %w", ErrInvalidDate)
		}
	}

	result := time.Date(year, time.Month(month), day, hour, minute, second, 0, time.Local)
	if result.Year() != year || result.Month() != time.Month(month) || result.Day() != day {
		return time.Time{}, ErrInvalidDate
	}

	return result, nil
}
