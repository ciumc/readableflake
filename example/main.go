// example/main.go
package main

import (
	"fmt"
	"strconv"
	"time"

	"github.com/ciumc/readableflake/v2"
	"github.com/sony/sonyflake/v2"
)

func main() {
	// 创建 readableflake 实例（只需传入 settings）
	settings := sonyflake.Settings{
		StartTime:      time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
		MachineID:      func() (int, error) { return 1, nil },
		CheckMachineID: func(id int) bool { return id == 1 },
	}

	rf, err := readableflake.Wrap(settings)
	if err != nil {
		panic(err)
	}

	fmt.Println(time.Now())
	fmt.Println("=== 可读 ID 生成示例 ===")

	// 生成原始 ID 并转换为可读格式
	rawID, _ := rf.NextID()
	fmt.Printf("原始 ID: %d\n", rawID)

	// 转换为各格式的可读 ID
	formats := []readableflake.Format{
		readableflake.FormatYear,
		readableflake.FormatYearMonth,
		readableflake.FormatYearMonthDay,
		readableflake.FormatYearMonthDayHour,
		readableflake.FormatYearMonthDayHourMinute,
		readableflake.FormatYearMonthDayHourMinuteSecond,
	}

	for _, format := range formats {
		readable := rf.ToReadableID(rawID, format)
		fmt.Printf("格式 %d: %s (长度: %d)\n", format, readable, len(readable))
	}

	fmt.Println("\n=== 双向转换验证 ===")
	readable := rf.ToReadableID(rawID, readableflake.FormatYearMonthDay)
	fmt.Printf("可读 ID: %s\n", readable)

	restored, err := rf.FromReadableID(readable)
	if err != nil {
		panic(err)
	}
	fmt.Printf("还原 ID: %d\n", restored)
	fmt.Printf("匹配: %v\n", restored == rawID)

	fmt.Println("\n=== 排序性验证 ===")
	id1, _ := rf.NextID()
	id2, _ := rf.NextID()

	r1 := rf.ToReadableID(id1, readableflake.FormatYearMonthDay)
	r2 := rf.ToReadableID(id2, readableflake.FormatYearMonthDay)
	fmt.Printf("字符串排序: %s < %s = %v\n", r1, r2, r1 < r2)

	n1, _ := strconv.ParseInt(r1, 10, 64)
	n2, _ := strconv.ParseInt(r2, 10, 64)
	fmt.Printf("数值排序: %d < %d = %v\n", n1, n2, n1 < n2)

	fmt.Println("\n=== 时间可读性验证 ===")
	id3, _ := rf.NextID()
	readableID := rf.ToReadableID(id3, readableflake.FormatYearMonthDay)
	date := readableID[:8]
	fmt.Printf("从 ID 直接读取日期: %s\n", date)

	fmt.Println("\n=== 零值 Settings 测试 ===")
	rf2, err := readableflake.Wrap(sonyflake.Settings{})
	if err != nil {
		panic(err)
	}
	id4, _ := rf2.NextID()
	readable4 := rf2.ToReadableID(id4, readableflake.FormatYearMonthDay)
	fmt.Printf("零值 settings 生成的可读 ID: %s\n", readable4)

	fmt.Println("\n=== 错误处理演示 ===")
	// 演示错误处理
	_, err = rf.FromReadableID("invalid")
	if err != nil {
		fmt.Printf("无效 ID 错误: %v\n", err)
	}

	_, err = rf.FromReadableID("2025023012345678") // 2月30日不存在
	if err != nil {
		fmt.Printf("无效日期错误: %v\n", err)
	}
}
