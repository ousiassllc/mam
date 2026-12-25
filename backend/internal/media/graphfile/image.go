package graphfile

import "strings"

// oneThread has a movie source decode its picture on one thread; ffmpeg before 6.0 does not know the option.
const oneThread = ":dec_threads=1"

// ImageSource is a filter graph source of the still picture at path. A graph can hold hundreds of them (every text and
// light of every cut), so each is read as an image: ffmpeg then closes the file, where the other demuxers keep it open
// to the end and run out of file descriptors. A path with a % is a pattern to that reader and is left to the default.
func ImageSource(path string) string {
	format := ":f=image2"
	if strings.Contains(path, "%") {
		format = ""
	}
	return "movie=filename=" + QuotedPath(path) + format + oneThread
}
