# RAG Backend — Golang & Local AI

**Backend intelligent de génération augmentée par récupération (RAG), développé en Golang, utilisant PostgreSQL avec pgvector et Ollama pour exploiter des modèles d'intelligence artificielle en local.**

## 🎯 Présentation du projet

RAG Backend est une API développée en Golang dont l'objectif est de mettre en œuvre une architecture RAG (*Retrieval-Augmented Generation*).

Le principe consiste à enrichir les réponses générées par un modèle de langage (LLM) en s'appuyant sur des informations issues de documents préalablement indexés et stockés dans une base de données vectorielle.

Le projet privilégie une architecture locale, permettant d'exécuter les modèles d'intelligence artificielle sans dépendre obligatoirement de services d'IA externes.

## 🏗️ Architecture technique

```text
              Utilisateur
                   |
                   v
          Frontend Next.js
              Port 3000
                   |
                   v
          RAG Backend (Go)
              Port 8080
                   |
          +--------+--------+
          |                 |
          v                 v
     PostgreSQL          Ollama
      + pgvector         Port 11434
          |                 |
          v                 v
   Recherche vectorielle   LLM
                         Qwen 2.5
                             |
                             v
                       Génération
                        de réponse
```

## 🛠️ Stack technique

| Composant | Technologie |
|---|---|
| Langage backend | Golang |
| Framework backend | Gin |
| ORM | GORM |
| Base de données | PostgreSQL |
| Extension vectorielle | pgvector |
| Intelligence artificielle | Ollama |
| Modèle LLM | qwen2.5:1.5b |
| Modèle d'embedding | nomic-embed-text |
| Frontend | Next.js |
| Conteneurisation | Docker / Docker Compose |
| Orchestration | Kubernetes |
| Automatisation Kubernetes | Go Operator |

## 🧠 Fonctionnement du RAG

Le fonctionnement général repose sur plusieurs étapes :

### 1. Ingestion des documents

Les documents sont transmis au backend afin de constituer une base de connaissances exploitable par le système.

Les fichiers sont stockés dans un répertoire persistant :

```text
/app/storage/uploads
```

### 2. Vectorisation (Embeddings)

Le modèle `nomic-embed-text`, exécuté avec Ollama, permet de transformer les données textuelles en représentations vectorielles.

Ces représentations facilitent la recherche sémantique.

### 3. Stockage vectoriel

Les données vectorielles sont stockées dans PostgreSQL grâce à l'extension pgvector.

Cette approche permet de conserver les données et de réaliser des recherches par similarité.

### 4. Recherche contextuelle

Lorsqu'un utilisateur pose une question, le système s'appuie sur les informations pertinentes de la base documentaire pour enrichir le contexte transmis au modèle de langage.

### 5. Génération de réponse

Le modèle `qwen2.5:1.5b`, exécuté localement avec Ollama, intervient dans la génération de la réponse à partir du contexte récupéré.

## 🗄️ Infrastructure et dépendances

Le backend s'appuie sur les composants suivants :

- **PostgreSQL + pgvector :** stockage des données et des vecteurs.
- **Ollama :** exécution locale des modèles d'intelligence artificielle.
- **nomic-embed-text :** génération des embeddings.
- **qwen2.5:1.5b :** modèle de génération de réponses.

PostgreSQL et Ollama sont exécutés indépendamment du backend afin de séparer les responsabilités et faciliter leur évolution.

## ⚙️ Configuration

Le backend utilise les variables d'environnement suivantes :

| Variable | Description |
|---|---|
| `DATABASE_URL` | Chaîne de connexion PostgreSQL |
| `OLLAMA_URL` | Adresse du serveur Ollama |
| `EMBEDDING_MODEL` | Modèle utilisé pour les embeddings |
| `LLM_MODEL` | Modèle utilisé pour la génération |

Exemple de configuration :

```env
DATABASE_URL=postgres://user:password@localhost:5432/bd_rag
OLLAMA_URL=http://localhost:11434
EMBEDDING_MODEL=nomic-embed-text
LLM_MODEL=qwen2.5:1.5b
```

**Important :** ne jamais publier de véritables identifiants ou mots de passe dans le repository.

## 🚀 Installation et exécution

### Prérequis

- Go installé.
- Docker et Docker Compose.
- PostgreSQL avec pgvector.
- Ollama installé.
- Modèles Ollama téléchargés.

### Récupération des modèles

```bash
ollama pull nomic-embed-text
ollama pull qwen2.5:1.5b
```

### Lancement des dépendances

Configurer PostgreSQL avec l'extension pgvector et démarrer Ollama.

Vérifier que les deux services sont accessibles depuis le backend.

### Lancement du backend

Configurer les variables d'environnement, puis exécuter :

```bash
go mod download
go run .
```

Le backend écoute sur le port `8080`.

### Conteneurisation

Le projet peut également être construit et exécuté avec Docker Compose :

```bash
docker compose up --build
```

## 🐳 Docker

Le backend est conçu pour être conteneurisé afin de faciliter son déploiement dans différents environnements.

L'image peut être construite et publiée sur Docker Hub :

```bash
docker build -t devgalsen/rag-backend:v1.0.0 .
docker push devgalsen/rag-backend:v1.0.0
```

## ☸️ Déploiement Kubernetes

Le backend a également été intégré dans un environnement Kubernetes.

Les ressources Kubernetes utilisées comprennent :

- **Deployment :** déploiement et gestion des réplicas du backend.
- **Service :** exposition interne du backend.
- **PersistentVolumeClaim (PVC) :** conservation des fichiers téléversés.
- **ConfigMap :** externalisation des paramètres de configuration.
- **Secret :** gestion des informations sensibles.
- **HPA :** mise à l'échelle horizontale automatique du backend.

Le stockage persistant est monté dans le conteneur sur :

```text
/app/storage/uploads
```

### Intégration avec un opérateur Kubernetes en Golang

Ce projet a également servi de cas d'utilisation pour le développement d'un opérateur Kubernetes personnalisé en Golang.

L'objectif est d'automatiser le déploiement et la gestion des composants applicatifs à travers des ressources Kubernetes personnalisées (CRD).

Le projet est notamment lié aux travaux réalisés sur **GoOperator**, qui permet de gérer les ressources nécessaires au déploiement d'applications backend.

## 📚 Compétences techniques mises en pratique

- Développement backend avec Golang.
- Conception d'API REST.
- Architecture Retrieval-Augmented Generation (RAG).
- Intégration de modèles LLM locaux.
- Génération et exploitation d'embeddings.
- Recherche vectorielle avec PostgreSQL et pgvector.
- Conteneurisation avec Docker.
- Gestion des configurations et des variables d'environnement.
- Déploiement et orchestration avec Kubernetes.
- Automatisation des déploiements avec un opérateur Kubernetes développé en Go.

## 👨‍💻 Auteur

**SenitDev**

- GitHub : https://github.com/Senitdev/my-rag-backend
- Docker Hub : https://hub.docker.com/u/devgalsen

---

*Projet personnel de développement et d'expérimentation autour de Golang, de l'intelligence artificielle locale, des architectures RAG et des technologies Cloud-Native.*
