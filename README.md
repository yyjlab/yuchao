# yuchao

个人英语练习台。把雅思样题、日常英语和运维英语里的错题留到下次主动重做。

## 本地预览

使用 Node.js 22.12+ 和 Go 1.24+。在项目根目录安装锁定的前端依赖、构建界面并启动应用：

```powershell
npm ci --registry=https://registry.npmmirror.com
npm run build
go run .
```

打开 [http://127.0.0.1:8080](http://127.0.0.1:8080)。首页按北京时间列出到期题，再安排 3 个新词、1 句默写和 1 篇短文。某类新题不足时，按剩余数量安排。数据保存在 `data/yuchao.sqlite`。

## 每天怎么练

在「练习库」选一种练法，也可以直接点首页今日任务。

- **背单词**。看中文和英文例句填空，拼出单词后核对，可听发音。
- **句子默写**。听本机英语语音后写出整句，核对词和顺序。设备没有英语语音时，可点「看原句再默写」。
- **短文写作**。按情境写初稿，对照范文和提示修改。初稿和修改稿都能在「错题记录 → 历史」回看，也会随备份迁移。
- **综合练习**。练听力、阅读、写作、口语、词汇和运维英语，也可在首页自行添加错题。

已排期的专项题可以点「自由练习」重做。只有按保存按钮完成的排期练习会记录成绩和作答。

1. **先理解材料。** 做一道官方练习，核对答案。遇到错题就写下题目、参考答案，以及自己容易误判的地方。
2. **到期先回忆。** 把答案说出来或写下来，再按「查看参考答案」。看到答案熟悉和能自己说出来是两种不同的结果。
3. **解释或举例。** 写一句自己为什么错，或者用同一种表达造一个新句子。选择「想起来了」或「还会错」，系统自动安排下一次。

连续答对的默认间隔为 1、3、7、14、30 天；答错隔一天再练，按北京时间的日期计算。间隔是第一版的规则，实际效果可根据长一点的练习记录调整。

在「错题记录」可以搜索、编辑和查看以前的作答。归档暂停这道题的复习，可在「查看已归档」中恢复。

学习设计参考[主动回忆实验](https://pubmed.ncbi.nlm.nih.gov/16507066/)、[自我解释实验](https://doi.org/10.1207/s15516709cog1803_3)和[间隔练习实验](https://digitalcommons.usf.edu/psy_facpub/1766/)。研究支持这些学习原则；它们没有为所有人确定一套最优复习间隔，也不预测雅思分数。

## 部署到 Kubernetes

### 发布前后端镜像

在 `master01` 上创建清单目录 `/opt/yuchao`，把 [local-storage.yaml](deploy/local-storage.yaml)、[backend.yaml](deploy/backend.yaml) 和 [frontend.yaml](deploy/frontend.yaml) 上传到这个目录。部署命令使用绝对路径和当前默认的 `kubectl` 设置。前端 Service `yuchao-fe` 提供网页，并通过 `yuchao-be:8080` 访问 API。

```bash
mkdir -p /opt/yuchao
```

先核对节点、存储以及已有资源。Linux 主机本身的检查见《Linux 基础信息采集》。

```bash
kubectl get nodes -L kubernetes.io/hostname
kubectl get storageclass,pv
kubectl get deployment,service,pvc
kubectl get secret yuchao-registry -o custom-columns=NAME:.metadata.name,TYPE:.type
```

后端需要名为 `yuchao` 的 PVC，数据挂载到 `/data`。已有可用 PVC 时直接复用。如果同一 PVC 仍由旧版 `yuchao` 应用写入，先备份并停下旧版再切换。

实验集群使用 `node01` 上的本地卷。首次部署先在 `node01` 上创建数据目录。后端的 UID 和 GID 都是 `10001`。

```bash
mkdir -p /var/lib/yuchao
chown 10001:10001 /var/lib/yuchao
chmod 0750 /var/lib/yuchao
```

回到 `master01`，应用已填好 `node01` 标签的存储清单。PVC 可等后端 Pod 调度时绑定。

```bash
kubectl apply -f /opt/yuchao/local-storage.yaml
```

**私有镜像仓库的拉取凭据。** 阿里云 ACR 仓库是私有的，拉取镜像需要有读取权限的 ACR 用户名和访问凭证密码。Jenkins 的 `docker login` 保存在它的执行环境里，工作节点拉取镜像时通过 `yuchao-registry` 读取凭据。这个 `kubernetes.io/dockerconfigjson` Secret 在前后端 Pod 所在的 `default` 命名空间创建一次即可。

上面的 Secret 检查返回 `NotFound` 时，按以下方式创建。如果已在 `master01` 当前账号登录，且 `$HOME/.docker/config.json` 仅保存这个 ACR 地址的凭据（凭据直接写在文件中），可以直接复用：

```bash
kubectl create secret generic yuchao-registry --type=kubernetes.io/dockerconfigjson \
  --from-file=.dockerconfigjson="$HOME/.docker/config.json"
```

如果只在 Jenkins 中登录过，或当前 Docker 配置无法直接复用，在 `master01` 用临时 Docker 配置登录。按提示输入 ACR 用户名和访问凭证密码。

```bash
registry=registry.cn-hangzhou.aliyuncs.com
registry_config=$(mktemp -d)
printf '{"auths":{"%s":{}}}\n' "$registry" > "$registry_config/config.json"
docker --config "$registry_config" login "$registry"
```

看到 `Login Succeeded` 后，创建 Secret 并清理临时配置。

```bash
kubectl create secret generic yuchao-registry --type=kubernetes.io/dockerconfigjson \
  --from-file=.dockerconfigjson="$registry_config/config.json"
rm -f -- "$registry_config/config.json"
rmdir -- "$registry_config"
```

如果 Pod 报 `FailedToRetrieveImagePullSecret`，先查 `yuchao-registry` 是否在 Pod 所在的命名空间。Secret 建好后 Kubernetes 会自动重试。如果仍报 `insufficient_scope`，再核对凭据里的域名和两个 ACR 仓库的拉取权限。

当前清单使用后端镜像 `:4` 和前端镜像 `:9`。先部署后端，确认就绪后再部署前端。发布新版本时，在对应清单里修改 `image`。

```bash
kubectl apply -f /opt/yuchao/backend.yaml
kubectl rollout status deployment/yuchao-be --timeout=180s
```

```bash
kubectl apply -f /opt/yuchao/frontend.yaml
kubectl rollout status deployment/yuchao-fe --timeout=180s
```

先运行 `kubectl port-forward service/yuchao-fe 8080:8080`。再从同一台机器的另一个终端核对首页和 API，预期都返回 `200`。

```bash
curl -fsS -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8080/
curl -fsS -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8080/api/samples
```

### 旧版单镜像流水线

发布前从有权限的终端核对当前集群、工作节点和存储条件：

```bash
kubectl config current-context
kubectl get nodes -L kubernetes.io/hostname
kubectl get storageclass
```

**一次性准备。** 为应用创建命名空间。有默认 StorageClass 时直接创建 PVC：

```bash
kubectl create namespace yuchao
kubectl -n yuchao apply -f deploy/pvc.yaml
```

如果实验集群仍没有默认 StorageClass，先创建命名空间，然后按下面的方式替代上述 PVC 创建步骤。登录选定的工作节点，仅一次创建数据库目录。容器内应用使用 UID 和 GID `10001`：

```bash
install -d -m 0750 -o 10001 -g 10001 /var/lib/yuchao
```

把 `deploy/local-storage.example.yaml` 里的 `REPLACE_WITH_NODE_HOSTNAME_LABEL` 替换为所选节点的实际标签值，再创建本地 PV 和对应的 PVC：

```bash
kubectl apply -f deploy/local-storage.example.yaml
sed '/^spec:/a\  storageClassName: yuchao' deploy/pvc.yaml | kubectl -n yuchao apply -f -
```

本地卷配置使用 `Retain`；在首个 Pod 调度之前，`WaitForFirstConsumer` 对应的 PVC 处于 `Pending` 是正常的。节点不可用时，从外部备份恢复到新节点或新集群。

**每次发布。** Jenkins 中建立名为 `yuchao` 的 Pipeline，选择从项目的 Git 仓库读取 `Jenkinsfile`。执行节点需要 Linux、Docker、kubectl，以及到镜像仓库和 Kubernetes API 的网络。凭据放在 Jenkins，应用命名空间内也需要能拉取目标镜像。私有仓库请先为该命名空间的默认 ServiceAccount 配置 `imagePullSecrets`。

| 参数 | 填写方式 |
| --- | --- |
| `DEPLOY` | 默认关闭，只构建并测试镜像。勾选后才推送和部署。 |
| `IMAGE_REPO` | 镜像完整地址，最后一段是 `/yuchao`。 |
| `REGISTRY_CREDENTIAL` | Jenkins 用户名密码凭据，默认 `yuchao-registry`。 |
| `KUBECONFIG_CREDENTIAL` | Jenkins Secret file 凭据，默认 `yuchao-kubeconfig`。 |
| `KUBE_CONTEXT` | kubeconfig 中经核对的目标 context。 |

流水线构建前端，运行 Go 测试，生成带 Git 提交号和构建号的镜像，最后检查 Deployment 是否就绪。SQLite 版本单副本运行，升级换镜像期间会有短暂停机。

**手动验证。** 从能访问集群 API 的终端运行端口转发，使用该终端所在电脑的 [http://127.0.0.1:8080](http://127.0.0.1:8080) 访问。第一版用于本机或受控的实验网络，应用没有登录功能：

```bash
kubectl -n yuchao port-forward service/yuchao 8080:8080
```

## 数据迁移

1. 在旧实例的「学习与数据」下载带版本的 JSON 备份，保存一份到集群之外。迁移前停止在旧实例继续录题或复习，再下载最后一份。
2. 让新实例挂载空卷，进入「学习与数据」恢复 JSON。已有记录的实例会拒绝覆盖。
3. 查看恢复返回的错题数和复习记录数，核对几条错题的下次复习日期，再切换到新实例。确认迁移完成后保留原备份。

备份保留错题、归档状态、听力文本、复习历史和到期时间，网页导入上限 16 MiB。当前版本可以导入 v1 和 v2 的备份。从 v1 升级前先导出备份。旧镜像不能读取迁移后的 v2 数据库；需要回滚时，用 v1 备份还原到旧版本的空实例。

高频词造句和英语闯关进度保存在浏览器本地，按协议、主机和端口区分。换浏览器或访问地址后会看到对应地址的进度。服务器的 JSON 备份只迁移错题和复习记录。
