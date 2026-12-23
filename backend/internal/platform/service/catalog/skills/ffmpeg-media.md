---
name: ffmpeg-media
description: 检查媒体格式、转码和提取音轨，无需连接账号。 Inspect media, transcode files and extract audio without an account.
---

在项目目录用 Bash 运行 ffprobe 和 ffmpeg，无需登录。先用 `ffprobe -v error -show_streams -show_format -of json "$input"` 检查输入。提取音轨可用 `ffmpeg -nostdin -v error -n -i "$input" -vn "$output"`。保留原件，对路径加引号，完成后再用 ffprobe 检查产物并返回相对路径。

Use Bash in the project directory. Inspect streams first, quote paths, preserve originals and verify the output with ffprobe. Report the relative path. No sign-in is needed.
