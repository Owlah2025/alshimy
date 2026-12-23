package youtube

import (
	"regexp"
	"strconv"
)

var isoDuration = regexp.MustCompile(`^P(?:(\d{1,4})W)?(?:(\d{1,4})D)?(?:T(?:(\d{1,5})H)?(?:(\d{1,5})M)?(?:(\d{1,6})S)?)?$`)

// parseDuration reads the length of a video, such as PT1H2M3S, in seconds.
// Anything it cannot read is 0, like P0D, the length of a running stream.
func parseDuration(value string) int {
	parts := isoDuration.FindStringSubmatch(value)
	if parts == nil {
		return 0
	}
	total := 0
	for index, seconds := range []int{7 * 86400, 86400, 3600, 60, 1} {
		if parts[index+1] == "" {
			continue
		}
		count, err := strconv.Atoi(parts[index+1])
		if err != nil {
			return 0
		}
		total += count * seconds
	}
	return total
}
