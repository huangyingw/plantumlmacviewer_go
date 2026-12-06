# 分支职责

本文件是各分支 / worktree 职责的权威登记。新建分支即登记，职责与实际偏离即更新。

集成线是远程的 `origin/integration`：本地各分支的 upstream 都指向它，改动经 `git pull` / `git push` 汇入。

| 分支 | worktree | 职责 | 状态 |
|---|---|---|---|
| `master` | 主检出（仓库根） | 主线。查看器的全部代码与文档：`main.go`、`ui/`、`plantuml/`、`Makefile`、`README.md`、测试与测试脚本。没有另行登记的任务都归这里 | active |
| `feature/auto-export-png` | `worktrees/feature/auto-export-png` | 渲染成功后自动导出 PNG 到源文件目录。已并入主线（`45e3fad`），之后的改进在 `master` 上做 | done |
| `dev` | 无 | 早期开发线，内容已全部并入 `master`，不再使用 | done |
