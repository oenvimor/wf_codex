# wf_codex

Go 服务封装本机 Codex App Server 的 stdio 协议。与 [wf_common](../wf_common/README.md) 同级放置，使用 `wf_common/trace` 传递调用链 ID。使用 Go 1.26，运行真实会话需要可用的 Codex CLI。

```go
import codex "wf_codex"
```

在应用启动时构造共享服务，关闭时释放子进程。通过 `WF_V2_CODEX_BIN` 指定可执行文件路径，默认从 PATH 查找 codex。

```go
svc, err := codex.New()
if err != nil {
    return err
}
defer svc.Close()
threadID, err := svc.StartThread(ctx, repositoryPath)
```

构造时启动子进程并完成 initialize 和 initialized 握手，初始化超时 30 秒，失败直接返回错误。后续请求串行复用该进程，排队和调用共用 30 秒超时。调用只创建会话，不发送任务内容。首次发送消息之前，空会话可能只存在于进程内存中。

```sh
go test -race ./...
WF_TEST_CODEX=1 go test -count=1 -run TestLocalCodex ./...
```

第二条命令会在临时目录中通过本机 Codex 创建两个测试会话。
