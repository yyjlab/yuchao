pipeline {
  agent any
  options {
    skipDefaultCheckout()
    disableConcurrentBuilds()
    timeout(time: 25, unit: 'MINUTES')
  }
  parameters {
    booleanParam(name: 'DEPLOY', defaultValue: false, description: '勾选后推送镜像并发布到 Kubernetes')
    string(name: 'IMAGE_REPO', defaultValue: '', description: '完整镜像仓库，路径末尾为 /yuchao')
    string(name: 'REGISTRY_CREDENTIAL', defaultValue: 'yuchao-registry', description: 'Jenkins 镜像仓库凭据 ID')
    string(name: 'KUBECONFIG_CREDENTIAL', defaultValue: 'yuchao-kubeconfig', description: 'Jenkins kubeconfig 文件凭据 ID')
    string(name: 'KUBE_CONTEXT', defaultValue: '', description: '部署目标 context')
  }
  stages {
    stage('检出') {
      steps {
        checkout scm
        script {
          def sha = sh(script: 'git rev-parse --short=12 HEAD', returnStdout: true).trim()
          def repo = params.IMAGE_REPO.trim()
          if (params.DEPLOY) {
            if (!(repo ==~ '[a-z0-9.-]+(:[0-9]+)?(/[a-z0-9][a-z0-9._-]*)*/yuchao')) {
              error('IMAGE_REPO 需填写完整的镜像仓库地址，路径末尾为 /yuchao')
            }
            if (!params.KUBE_CONTEXT.trim()) {
              error('KUBE_CONTEXT 需填写已确认的目标集群')
            }
            env.YUCHAO_REGISTRY = repo.split('/')[0]
          } else {
            repo = 'yuchao'
          }
          env.YUCHAO_IMAGE = repo + ':' + sha + '-' + env.BUILD_NUMBER
        }
      }
    }
    stage('构建与测试') {
      steps {
        sh 'docker build -t "$YUCHAO_IMAGE" .'
      }
    }
    stage('推送镜像') {
      when { expression { params.DEPLOY } }
      steps {
        withCredentials([usernamePassword(credentialsId: params.REGISTRY_CREDENTIAL, usernameVariable: 'YU_REGISTRY_USER', passwordVariable: 'YU_REGISTRY_PASSWORD')]) {
          sh '''#!/bin/sh
set -eu
set +x
DOCKER_CONFIG=$(mktemp -d)
export DOCKER_CONFIG
trap 'rm -f -- "$DOCKER_CONFIG/config.json"; rmdir -- "$DOCKER_CONFIG"' EXIT
printf '%s' "$YU_REGISTRY_PASSWORD" | docker login "$YUCHAO_REGISTRY" -u "$YU_REGISTRY_USER" --password-stdin
docker push "$YUCHAO_IMAGE"
'''
        }
      }
    }
    stage('发布到 Kubernetes') {
      when { expression { params.DEPLOY } }
      steps {
        withCredentials([file(credentialsId: params.KUBECONFIG_CREDENTIAL, variable: 'YU_KUBECONFIG')]) {
          withEnv(['YU_CONTEXT=' + params.KUBE_CONTEXT.trim()]) {
            sh '''#!/bin/sh
set -eu
kubectl --kubeconfig "$YU_KUBECONFIG" --context "$YU_CONTEXT" -n yuchao get pvc yuchao
rendered=$(mktemp)
trap 'rm -f -- "$rendered"' EXIT
sed "s|__YUCHAO_IMAGE__|$YUCHAO_IMAGE|g" deploy/app.yaml > "$rendered"
kubectl --kubeconfig "$YU_KUBECONFIG" --context "$YU_CONTEXT" -n yuchao apply -f "$rendered"
kubectl --kubeconfig "$YU_KUBECONFIG" --context "$YU_CONTEXT" -n yuchao rollout status deployment/yuchao --timeout=150s
'''
          }
        }
      }
    }
  }
}
