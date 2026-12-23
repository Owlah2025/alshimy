package youtubetest

import (
	"fmt"
	"time"
)

// Everything here is invented. No title may be taken for the sheikh's
// (constitution VI).
const (
	ChannelID       = "UCtestchannel00000000001"
	ChannelTitle    = "قناة تجريبية"
	ChannelHandle   = "test-channel"
	ChannelUsername = "testchannel"
	UploadsID       = "UUtestchannel00000000001"

	OtherChannelID = "UCtestchannel00000000002"

	MainPlaylist        = "PLtestmain0001"
	NewestFirstPlaylist = "PLtestnewest01"
	OtherPlaylist       = "PLtestother001"
)

// VideoID gives the id of the test video with this number.
func VideoID(number int) string { return fmt.Sprintf("testvid%04d", number) }

// startSet is the playlist of the artboard, 26 videos of which 24 can be
// imported, one with the newest first, and one of another channel.
func (s *Server) startSet() {
	first := time.Date(2026, time.January, 1, 18, 0, 0, 0, time.UTC)
	fill := func(id, title, channelID string, numbers []int, newestFirst bool) {
		list := &playlist{id: id, title: title, channel: channelID}
		s.playlists[id] = list
		s.knowChannel(channelID)
		for place, number := range numbers {
			day := place
			if newestFirst {
				day = len(numbers) - 1 - place
			}
			published := first.AddDate(0, 0, 7*day)
			videoTitle, duration := fmt.Sprintf("درس تجريبي %d", day+1), 1800+60*number
			s.set(Command{
				Video: VideoID(number), Title: &videoTitle, Channel: &channelID,
				DurationSec: &duration, PublishedAt: &published,
			})
			list.videos = append(list.videos, VideoID(number))
		}
	}
	span := func(from, count int) []int {
		numbers := make([]int, count)
		for index := range numbers {
			numbers[index] = from + index
		}
		return numbers
	}
	fill(MainPlaylist, "سلسلة تجريبية", ChannelID, span(1, 26), false)
	s.videos[VideoID(7)].Privacy = "private"
	s.videos[VideoID(19)].Embeddable = false
	fill(NewestFirstPlaylist, "سلسلة تجريبية من الأحدث", ChannelID, span(101, 3), true)
	fill(OtherPlaylist, "سلسلة تجريبية من قناة تانية", OtherChannelID, span(201, 3), false)
}
