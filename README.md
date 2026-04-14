# ReadableFlake

将 Sonyflake ID 转换为人类可读格式的 Go 库。

## 简介

Sonyflake 生成的 ID 是 64 位整数，虽然保证了唯一性和排序性，但人类难以直接阅读和记忆。ReadableFlake 将这些 ID 转换为带有时间前缀的可读格式，例如：

```
原始 ID: 1234567890123456789
可读 ID: 2025041401234567890
```

可读 ID 保持以下特性：
- **唯一性**：每个 ID 仍然唯一
- **排序性**：字符串和数值排序均保持时间顺序
- **可读性**：时间前缀可直接识别日期/时间

## 安装

### v2 (推荐)

```bash
go get github.com/ciumc/readableflake/v2
```

### v1

```bash
go get github.com/ciumc/readableflake/v1
```

## 使用

### 基本用法

```go
package main

import (
    "fmt"
    "time"

    readableflake "github.com/ciumc/readableflake/v2"
    "github.com/sony/sonyflake/v2"
)

func main() {
    // 创建 ReadableFlake 实例
    settings := sonyflake.Settings{
        StartTime: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
        MachineID: func() (int, error) { return 1, nil },
    }

    rf, err := readableflake.Wrap(settings)
    if err != nil {
        panic(err)
    }

    // 生成原始 ID
    rawID, _ := rf.NextID()

    // 转换为可读格式
    readable := rf.ToReadableID(rawID, readableflake.FormatYearMonthDay)
    fmt.Printf("可读 ID: %s\n", readable)
    // 输出: 可读 ID: 20250414012345678

    // 解析回原始 ID
    restored, err := rf.FromReadableID(readable)
    if err != nil {
        panic(err)
    }
    fmt.Printf("还原 ID: %d\n", restored)
    fmt.Printf("匹配: %v\n", restored == rawID)
    // 输出: 还原 ID: 1234567890123456
    // 输出: 匹配: true
}
```

### 格式选项

支持 6 种时间精度格式：

| 格式 | 常量 | 示例输出 | 说明 |
|------|------|----------|------|
| 年 | `FormatYear` | `2025012345678` | 时间前缀 4 位 |
| 年月 | `FormatYearMonth` | `202504123456789` | 时间前缀 6 位 |
| 年月日 | `FormatYearMonthDay` | `2025041412345678` | 时间前缀 8 位（默认） |
| 年月日时 | `FormatYearMonthDayHour` | `20250414151234567` | 时间前缀 10 位 |
| 年月日时分 | `FormatYearMonthDayHourMinute` | `202504141530123456` | 时间前缀 12 位 |
| 年月日时分秒 | `FormatYearMonthDayHourMinuteSecond` | `2025041415300012345` | 时间前缀 14 位 |

### 排序性验证

可读 ID 保持排序性：

```go
id1, _ := rf.NextID()
id2, _ := rf.NextID()

r1 := rf.ToReadableID(id1, readableflake.FormatYearMonthDay)
r2 := rf.ToReadableID(id2, readableflake.FormatYearMonthDay)

// 字符串排序
fmt.Printf("字符串排序: %s < %s = %v\n", r1, r2, r1 < r2)

// 数值排序
n1, _ := strconv.ParseInt(r1, 10, 64)
n2, _ := strconv.ParseInt(r2, 10, 64)
fmt.Printf("数值排序: %d < %d = %v\n", n1, n2, n1 < n2)
```

## API

### `Wrap(settings) (*ReadableFlake, error)`

创建 ReadableFlake 实例。

**参数：**
- `settings`: Sonyflake 配置，`StartTime` 为零时使用默认值

**返回：**
- `*ReadableFlake`: ReadableFlake 实例
- `error`: 创建失败时的错误

### `ToReadableID(id, format) string`

将原始 ID 转换为可读格式。

**参数：**
- `id`: 原始 Sonyflake ID（v1: `uint64`, v2: `int64`）
- `format`: 时间精度格式，无效时回退到 `FormatYearMonthDay`

**返回：**
- `string`: 可读 ID 字符串

### `FromReadableID(readableID) (id, error)`

将可读 ID 解析回原始 ID。

**参数：**
- `readableID`: 可读 ID 字符串

**返回：**
- `id`: 原始 Sonyflake ID
- `error`: 解析失败时的错误

### 错误类型

| 错误 | 说明 |
|------|------|
| `ErrInvalidReadableIDFormat` | ID 格式无效（长度不足、非法字符） |
| `ErrInvalidDate` | 日期无效（如 2月30日） |
| `ErrTimeOutOfRange` | 时间超出有效范围（早于 startTime） |

## 版本差异

| 特性 | v1 | v2 |
|------|----|----|
| Sonyflake 版本 | `github.com/sony/sonyflake` | `github.com/sony/sonyflake/v2` |
| ID 类型 | `uint64` | `int64` |
| MachineID 类型 | `uint16` | `int` |
| 默认 StartTime | 2014-09-01 | 2025-01-01 |
| 自定义 TimeUnit | ❌ | ✅ |
| 自定义 BitsSequence | ❌ | ✅ |
| 自定义 BitsMachineID | ❌ | ✅ |

## 时区处理

- **输出**：使用系统本地时区（`time.Local`），提高可读性
- **输入**：解析时使用系统本地时区
- **内部**：统一使用 Sonyflake 的 UTC 处理方式

## 设计原理

可读 ID 结构：

```
[时间前缀][压缩值]
```

- **时间前缀**：根据格式提取的日期/时间字符串
- **压缩值**：将 `offset + machineID + sequence` 组合并转换为十进制

压缩值位数计算：
```go
// 每 3 位二进制约等于 1 位十进制（log10(2) ≈ 0.33）
decimalDigits = (offsetBits + machineBits + seqBits + 3) / 3
```

## License

MIT