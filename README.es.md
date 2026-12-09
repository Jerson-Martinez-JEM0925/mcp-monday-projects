# mcp-monday-projects

[English](README.md) · **Español** · [Sitio del proyecto](https://jersonmartinez.github.io/mcp-monday-projects/es/)

[![CI](https://github.com/jersonmartinez/mcp-monday-projects/actions/workflows/ci.yaml/badge.svg)](https://github.com/jersonmartinez/mcp-monday-projects/actions/workflows/ci.yaml)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

Servidor [Model Context Protocol](https://modelcontextprotocol.io/) para monday.com, escrito en Go y pensado primero para Docker. Funciona con cualquier cliente MCP que soporte el transporte stdio.

## Funciones

- **120 herramientas MCP tipadas** (112 con el nivel de acceso por defecto y 8 borrados permanentes con `full`) para workspaces, tableros, grupos, columnas, items, operaciones masivas, usuarios y equipos, updates, etiquetas, reportes, dependencias y verificación, más 4 prompts reutilizables.
- **Escrituras validadas**: valores amigables (`"Done"`, `"2026-10-01"`, `[user_id]`) se comprueban contra el esquema real del tablero antes de cualquier mutación. Ver [docs/COLUMN_VALUES.md](docs/COLUMN_VALUES.md).
- **Seguro por construcción**: archivar es lo predeterminado; los borrados permanentes exigen `MCP_ACCESS_LEVEL=full` y `confirm: true`; las operaciones masivas se limitan a 50 filas, usan `dry_run: true` por defecto y validan todo o nada.
- **Niveles de acceso y política de escritura**: `MCP_ACCESS_LEVEL=read|write|full` decide qué herramientas existen; `MCP_WRITE_TOOL_ALLOWLIST`, `MONDAY_WORKSPACE_ID` y las listas de tableros y workspaces acotan las mutaciones. Ver [docs/CAPABILITIES.md](docs/CAPABILITIES.md).
- **Reportes operativos**: resumen, carga de trabajo, vencidos, estancados, standup, salud 0 a 100, exportación Markdown y CSV.
- **Plantillas de tablero**: `provision_board_from_template` crea tableros con columnas, grupos e items semilla validados.
- **Autodescriptivo**: `list_tool_catalog` y `search_tools` devuelven categoría, capacidad y pistas de solo lectura o destructivo.
- **Transportes**: stdio por defecto; Streamable HTTP opcional con `/healthz`, `/readyz` y `/mcp`, autenticación bearer por solicitud, clave de cliente, límites de tamaño y de tasa.

## Inicio rápido

```bash
cp .env.example .env
# Define MONDAY_API_TOKEN en .env
make validate
make tools          # lista las herramientas registradas
make probe TOOL=get_me
make run            # servidor stdio para un cliente MCP
```

Solo se requieren Docker y Docker Compose. Cada versión publica una imagen multi-arquitectura `ghcr.io/jersonmartinez/mcp-monday-projects:<versión>`. La configuración de clientes MCP está en [docs/SETUP.md](docs/SETUP.md) y el despliegue en [docs/es/DEPLOYMENT.md](docs/es/DEPLOYMENT.md).

## Seguro por diseño

![Capas de permisos](docs/assets/permission-layers.svg)

Una llamada atraviesa el token de monday, el nivel de acceso, el perfil y las listas de herramientas, los límites de workspace y tablero y, al final, las compuertas `dry_run` y `confirm`. Empieza con `MCP_ACCESS_LEVEL=read` y agrega solo lo necesario. Ver [docs/es/SECURITY_MODEL.md](docs/es/SECURITY_MODEL.md) y [docs/es/WORKFLOWS.md](docs/es/WORKFLOWS.md).

## Configuración esencial

| Variable | Obligatoria | Por defecto | Propósito |
|---|---:|---|---|
| `MONDAY_API_TOKEN` | sí | n/d | Token de API de monday.com |
| `MCP_ACCESS_LEVEL` | no | `write` | `read`, `write` o `full` |
| `MONDAY_WORKSPACE_ID` | no | n/d | Confina toda lectura y escritura a un workspace |
| `MONDAY_WRITE_BOARD_ALLOWLIST` | no | n/d | IDs de tableros permitidos para mutaciones |
| `MCP_WRITE_TOOL_ALLOWLIST` | no | vacío | Herramientas de escritura expuestas, nombres exactos |
| `MCP_TOOL_PROFILE` | no | `full` | `full`, `read_only`, `developer`, `devops` o `project_manager` |
| `MCP_TRANSPORT` | no | `stdio` | `stdio` o `streamable-http` |
| `MCP_CLIENT_KEY` | no | n/d | Clave compartida exigida en `X-MCP-Client-Key` (HTTP) |

La tabla completa de variables está en el [README en inglés](README.md#configuration).

## Arquitectura

```text
Herramientas MCP → servicios de aplicación → modelos de dominio → puerto monday → transporte GraphQL
```

![Arquitectura: cliente MCP, capas del servidor y API de monday.com](docs/assets/architecture.svg)

La capa de protocolo nunca construye GraphQL. Las decisiones están en [docs/adr](docs/adr/README.md).

## Documentación

| Documento | Contenido |
|---|---|
| [docs/es/WORKFLOWS.md](docs/es/WORKFLOWS.md) | Flujos seguros y límites de aprobación |
| [docs/es/SECURITY_MODEL.md](docs/es/SECURITY_MODEL.md) | Capas de permisos y mínimo privilegio |
| [docs/es/DEPLOYMENT.md](docs/es/DEPLOYMENT.md) | Despliegue y endurecimiento |
| [docs/LLM_GUIDE.md](docs/LLM_GUIDE.md) | Guía para modelos (inglés) |
| [docs/TOOLS.md](docs/TOOLS.md) | Referencia generada de herramientas (inglés) |
| [docs/USAGE.md](docs/USAGE.md) | Guía por tareas (inglés) |
| [docs/RELEASING.md](docs/RELEASING.md) | Versionado y publicación (inglés) |

## Contribuir

Parte de un issue, crea una épica si el trabajo abarca varios, usa Conventional Commits y abre PRs listos para revisión. Ver [CONTRIBUTING.md](CONTRIBUTING.md), [GOVERNANCE.md](GOVERNANCE.md) y [SECURITY.md](SECURITY.md).

## Licencia

MIT. Ver [LICENSE](LICENSE).
