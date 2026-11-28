package collect

import (
	"strconv"
	"time"
)

// isValidPhone 中国大陆手机号：11 位数字，1 开头，第二位 3-9。
func isValidPhone(s string) bool {
	if len(s) != 11 || s[0] != '1' || s[1] < '3' || s[1] > '9' {
		return false
	}
	for i := 0; i < 11; i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// idCardWeights 与校验位映射按 GB 11643-1999（ISO 7064:1983 MOD 11-2）。
var idCardWeights = [17]int{7, 9, 10, 5, 8, 4, 2, 1, 6, 3, 7, 9, 10, 5, 8, 4, 2}

const idCardCheckChars = "10X98765432"

// isValidIDCard 18 位居民身份证号：17 位数字 + 校验位（X 大小写不限），
// 出生日期段必须真实存在且不晚于当前年份。
func isValidIDCard(s string) bool {
	if len(s) != 18 {
		return false
	}
	if s[16] == 'X' || s[16] == 'x' {
		return false // 校验位只在末位，倒数第二位必须是数字
	}
	sum := 0
	for i := 0; i < 17; i++ {
		d := int(s[i] - '0')
		if d < 0 || d > 9 {
			return false
		}
		sum += d * idCardWeights[i]
	}
	if upperByte(s[17]) != idCardCheckChars[sum%11] {
		return false
	}
	year, err1 := strconv.Atoi(s[6:10])
	month, err2 := strconv.Atoi(s[10:12])
	day, err3 := strconv.Atoi(s[12:14])
	if err1 != nil || err2 != nil || err3 != nil {
		return false
	}
	if year < 1900 || year > time.Now().Year() || month < 1 || month > 12 {
		return false
	}
	d := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	return d.Year() == year && int(d.Month()) == month && d.Day() == day
}

func upperByte(b byte) byte {
	if b >= 'a' && b <= 'z' {
		return b - 'a' + 'A'
	}
	return b
}
