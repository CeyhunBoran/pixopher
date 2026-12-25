# pixopher over MCP

The guide below shows shell commands. You call tools instead:

| In the guide | Tool call |
| --- | --- |
| which documents are there? | `pixopher_list` `{}` |
| `pxo new potion.pxo --size 16x16` | `pixopher_new` `{"file": "potion.pxo", "size": "16x16"}` |
| `pxo import hero.png hero.pxo` | `pixopher_import` `{"image": "hero.png", "file": "hero.pxo"}`; `layer import` is a line of a script |
| `pxo run -m "block in" <<'EOF' ... EOF` | `pixopher_run` `{"file": "potion.pxo", "message": "block in", "script": "..."}`: the script is the lines between the two `EOF` |
| a drawing or editing command, such as `pxo rect 6,2 4,4 ink`, `pxo palette add ...`, `pxo lint fix` | a line of a `pixopher_run` script, without `pxo` |
| `pxo look --critique` | `pixopher_look` `{"file": "potion.pxo", "critique": true}`: the image comes back in the result |
| `pxo show`, `pxo info`, `pxo lint`, `pxo export` | `pixopher_show`, `pixopher_info`, `pixopher_lint`, `pixopher_export` |
| `pxo palette save hero.gpl` | `pixopher_export` `{"file": "potion.pxo", "out": "hero.gpl"}` |
| `pxo tileset autotile grass -f grass.pxo -o tiles.pxo --preview map.png` | `pixopher_autotile` `{"file": "grass.pxo", "layer": "grass", "out": "tiles.pxo", "preview": "map.png"}`: the map comes back as an image |
| `pxo undo`, `redo`, `log`, `checkpoint`, `restore` | `pixopher_history` with that `action` |
| any other command that only reads, such as `pxo palette list` or `pxo diff --grid` | `pixopher_read` `{"file": "potion.pxo", "command": "palette list"}` |
| `pxo guide shading`, `pxo help rect` | `pixopher_guide` `{"topic": "shading"}`, `{"topic": "rect"}` |

- A flag is a field with `_` for `-`: `--all-frames` is `"all_frames": true`.
- `file` is always needed: `pxo use` and `$PIXOPHER_FILE` don't apply. Paths are relative to the server's root and can't leave it (`outside_root`).
- In a script, a letter grid goes between a line that ends in `<<` and a line `>>`:

```
grid 6,8 <<
w..w
.oo.
>>
```

