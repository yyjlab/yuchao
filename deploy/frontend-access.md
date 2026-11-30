# 前端 HTTPS 和登录认证

`yuchao-fe` 默认提供内网 HTTP。启用 HTTPS 模式后，浏览器会提示输入账号和密码。认证覆盖首页、静态文件和 `/api/`，健康探针可以直接访问 `/healthz`。所有访问该站点的账号共享同一套学习数据。

## 启用

1. 切换前停用路由器上的公网转发规则。先用 Jenkins 发布包含本功能的前端镜像。
2. 在 `master01` 上把 [frontend-access.patch.yaml](frontend-access.patch.yaml) 上传至 `/opt/yuchao/`，并把浏览器信任的证书链和私钥分别放到 `/opt/yuchao/tls.crt` 和 `/opt/yuchao/tls.key`。证书须覆盖用户实际访问的域名或 IP。
3. 首次用 `htpasswd` 创建 `yuchao` 账号，按提示输入强密码。Rocky Linux 的 `httpd-tools` 软件包提供此命令。证书私钥和密码文件仅保存在服务器和 Kubernetes Secret 中。

```bash
umask 077
htpasswd -cB /opt/yuchao/htpasswd yuchao
```

4. 创建前端使用的 Secret。

```bash
kubectl create secret generic yuchao-access \
  --from-file=tls.crt=/opt/yuchao/tls.crt \
  --from-file=tls.key=/opt/yuchao/tls.key \
  --from-file=htpasswd=/opt/yuchao/htpasswd
```

5. 以补丁更新现有 Deployment。补丁只切换前端协议、探针和认证配置。

```bash
kubectl patch deployment yuchao-fe --type=strategic --patch-file /opt/yuchao/frontend-access.patch.yaml
```

## 验证

确认前端滚动更新完成。下面以 NodePort `30081`、虚拟机 `192.168.10.100` 和示例域名 `yuchao.example.com` 为例。用证书上的实际域名替换示例域名。匿名请求首页和 API 均应返回 `401`。最后一条会提示输入密码，正确账号应收到 `200`。

```bash
kubectl rollout status deployment/yuchao-fe --timeout=180s
kubectl get service yuchao-fe
curl -sS -o /dev/null -w '%{http_code}\n' --resolve yuchao.example.com:30081:192.168.10.100 https://yuchao.example.com:30081/
curl -sS -o /dev/null -w '%{http_code}\n' --resolve yuchao.example.com:30081:192.168.10.100 https://yuchao.example.com:30081/api/samples
curl -sS -o /dev/null -w '%{http_code}\n' --resolve yuchao.example.com:30081:192.168.10.100 --user yuchao https://yuchao.example.com:30081/api/samples
```

验证通过后再恢复公网转发，使用 `https://` 和证书匹配的地址访问。后续 Jenkins 换镜像时会沿用 Deployment 的认证配置。需要重新应用基础清单时，在清单中保留本补丁的 HTTPS 探针、Secret 挂载和 `YUCHAO_ACCESS_MODE` 设置。
