# Despliegue

## Elegir transporte

| Transporte | Cuándo | Autenticación |
|---|---|---|
| stdio (por defecto) | Una persona; el cliente MCP inicia el contenedor | Token por entorno o archivo OAuth |
| Streamable HTTP | Uso compartido o remoto tras un proxy inverso | Bearer por solicitud más `MCP_CLIENT_KEY` |

## Fijar la imagen

Cada versión publica `ghcr.io/jersonmartinez/mcp-monday-projects` como `X.Y.Z`
(inmutable), `X.Y` y `latest`. Fija la versión exacta, o su digest, en todo lo
que importe:

```bash
docker pull ghcr.io/jersonmartinez/mcp-monday-projects:X.Y.Z
docker inspect --format '{{index .RepoDigests 0}}' ghcr.io/jersonmartinez/mcp-monday-projects:X.Y.Z
```

## Entrada del cliente MCP (stdio)

```json
{
  "mcpServers": {
    "monday": {
      "command": "docker",
      "args": [
        "run", "--rm", "-i",
        "--env-file", "/ruta/absoluta/al/.env",
        "ghcr.io/jersonmartinez/mcp-monday-projects:X.Y.Z"
      ]
    }
  }
}
```

Mantén el token en el `.env` referenciado, no en la configuración del cliente.

## Contenedor endurecido

El proceso corre sin privilegios sobre una imagen distroless. Estas opciones
añaden defensa en profundidad:

```bash
docker run --rm -i \
  --read-only \
  --cap-drop ALL \
  --security-opt no-new-privileges:true \
  --env-file /ruta/absoluta/al/.env \
  ghcr.io/jersonmartinez/mcp-monday-projects:X.Y.Z
```

En Compose: `read_only: true`, `cap_drop: [ALL]` y
`security_opt: ["no-new-privileges:true"]`.

### Archivo de token OAuth y renovación

El `compose.yaml` monta `${HOME}/.config/mcp-monday` en `/oauth` como solo
lectura. Monday rota los refresh tokens, así que la renovación al arrancar
necesita un directorio escribible; si es de solo lectura se omite y un token
vencido debe renovarse con `make oauth-refresh` o un nuevo login. Para renovación
automática monta un directorio dedicado con lectura y escritura que contenga solo
el archivo de token, con permisos exclusivos del propietario.

## Streamable HTTP

```bash
MCP_TRANSPORT=streamable-http
MCP_HTTP_HOST=0.0.0.0          # solo dentro de un contenedor, tras un proxy
MCP_AUTH_MODE=request
MCP_CLIENT_KEY=<secreto generado>
MCP_HTTP_REQUIRE_TLS=true
```

Los endpoints son `/healthz`, `/readyz` y `/mcp`. No expongas el puerto
directamente. Usa `MCP_ALLOWED_TOKEN_PREFIXES` y los límites de tasa y tamaño de
la tabla de configuración del README.

## Versiones y reversión

Para actualizar, cambia la versión fijada. Para revertir, fija la `X.Y.Z`
anterior: las etiquetas publicadas son inmutables. Ver [RELEASING.md](../RELEASING.md).
