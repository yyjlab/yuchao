pipeline {
  agent any
  options {
    skipDefaultCheckout()
    disableConcurrentBuilds()
    timeout(time: 25, unit: 'MINUTES')
  }
  environment {
    ACR_HOST = 'registry.cn-hangzhou.aliyuncs.com'
    ACR_NAMESPACE = 'yuchao-pro'
  }
  stages {
    stage('检出和准备') {
      steps {
        checkout scm
        script {
          def app = env.JOB_BASE_NAME
          def dockerfile = [
            'yuchao-fe': 'Dockerfile.frontend',
            'yuchao-be': 'Dockerfile.backend'
          ][app]
          if (!dockerfile) {
            error("无法识别 Job ${app}。请使用 yuchao-fe 或 yuchao-be。")
          }

          def sha = sh(script: 'git rev-parse --short=12 HEAD', returnStdout: true).trim()
          env.YUCHAO_APP = app
          env.YUCHAO_DOCKERFILE = dockerfile
          env.YUCHAO_IMAGE = "${env.ACR_HOST}/${env.ACR_NAMESPACE}/${env.YUCHAO_APP}:${sha}-${env.BUILD_NUMBER}"
          env.YUCHAO_KUBE_CONTEXT = sh(script: 'kubectl config current-context', returnStdout: true).trim()
          if (!env.YUCHAO_KUBE_CONTEXT) {
            error('未设置 Kubernetes context。')
          }
        }
        sh '''#!/bin/sh
set -eu
docker info --format '{{.ServerVersion}}'
namespace=$(kubectl --context "$YUCHAO_KUBE_CONTEXT" get "deployment/$YUCHAO_APP" -o jsonpath='{.metadata.namespace}')
[ "$namespace" = default ] || {
  echo "目标 Deployment 位于 $namespace，预期为 default" >&2
  exit 1
}
'''
      }
    }
    stage('构建镜像') {
      steps {
        sh 'docker build -f "$YUCHAO_DOCKERFILE" -t "$YUCHAO_IMAGE" .'
      }
    }
    stage('推送镜像') {
      steps {
        sh 'docker push "$YUCHAO_IMAGE"'
      }
    }
    stage('发布到 Kubernetes') {
      steps {
        sh '''#!/bin/sh
set -eu
kubectl --context "$YUCHAO_KUBE_CONTEXT" --namespace default set image "deployment/$YUCHAO_APP" "$YUCHAO_APP=$YUCHAO_IMAGE"
kubectl --context "$YUCHAO_KUBE_CONTEXT" --namespace default rollout status "deployment/$YUCHAO_APP" --timeout=180s
'''
      }
    }
  }
  post {
    cleanup {
      sh '''#!/bin/sh
[ -n "${YUCHAO_IMAGE:-}" ] || exit 0
if docker image inspect "$YUCHAO_IMAGE" >/dev/null 2>&1; then
  docker image rm "$YUCHAO_IMAGE" || echo "本地镜像清理失败：$YUCHAO_IMAGE" >&2
fi
'''
    }
  }
}
