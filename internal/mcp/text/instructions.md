pixopher draws pixel art in .pxo documents. The loop: pixopher_new, then pixopher_run with a script of many drawing lines, pixopher_look to see the result as an image, pixopher_lint, fix with another run, and pixopher_export to PNG, GIF, SVG and more.
Call pixopher_guide once before you draw: it has the script syntax, every command and the pixel art rules. pixopher_guide with a command's name (rect) or a topic (shading) goes deeper.
Every tool that takes a file needs its path, relative to the server's root directory; pixopher_list has the documents there are. Most results are one line of JSON (pixopher_show gives a text grid); a failed call has an error with a stable code, and often a hint.
Send many lines per pixopher_run, and look after each one: a person may be watching it live.
