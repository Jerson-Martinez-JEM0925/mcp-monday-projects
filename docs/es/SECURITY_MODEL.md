# Modelo de seguridad y mínimo privilegio

Describe los controles actuales, cómo se combinan y cómo elegir una
configuración mínima. La referencia normativa es
[CAPABILITIES.md](../CAPABILITIES.md) (en inglés); el reporte de
vulnerabilidades está en [SECURITY.md](../../SECURITY.md).

![Capas de permisos desde el token de monday hasta la confirmación por llamada](../assets/permission-layers.svg)

## Capas

1. **Token de monday.** El servidor no puede más que la cuenta del token. Usa la cuenta con la membresía más acotada que funcione y, con OAuth, solicita solo los scopes necesarios (`MCP_OAUTH_SCOPES`).
2. **Nivel de acceso.** `MCP_ACCESS_LEVEL` es `read`, `write` (por defecto) o `full`. Las herramientas por encima del nivel no se registran.
3. **Perfil y lista de herramientas.** `MCP_TOOL_PROFILE` acota el descubrimiento. `MCP_WRITE_TOOL_ALLOWLIST` limita las herramientas de escritura a una lista exacta.
4. **Listas de alcance.** `MONDAY_WORKSPACE_ID` confina cada llamada a un workspace. `MONDAY_WRITE_BOARD_ALLOWLIST` y `MONDAY_WRITE_WORKSPACE_ALLOWLIST` delimitan las mutaciones.
5. **Compuertas por llamada.** Las herramientas masivas usan `dry_run: true` por defecto con tope de 50 filas. Archivar tableros o grupos y borrar de forma permanente requieren `confirm: true`.

## Puntos de partida recomendados

| Caso | Configuración |
|---|---|
| Reportes y análisis | `MCP_ACCESS_LEVEL=read` |
| Asistente que edita un tablero de equipo | `write`, `MONDAY_WORKSPACE_ID`, `MONDAY_WRITE_BOARD_ALLOWLIST` y una `MCP_WRITE_TOOL_ALLOWLIST` corta |
| Aprovisionamiento en pruebas | `write` con `MONDAY_WRITE_WORKSPACE_ALLOWLIST` apuntando al workspace de pruebas |
| Limpieza con borrados permanentes | `full`, solo mientras dure la tarea |

## Secretos

- Guarda `MONDAY_API_TOKEN`, `MCP_OAUTH_CLIENT_SECRET` y `MCP_CLIENT_KEY` en `.env` (ignorado por Git) o en un gestor de secretos. Nunca en compose, imágenes, workflows o issues.
- Los archivos de token OAuth se crean con permisos `0600`.
- Los perfiles contienen el *nombre* de la variable con el token, nunca el token.

## Transporte HTTP

Usa stdio salvo que necesites acceso remoto. Con Streamable HTTP mantén
`MCP_AUTH_MODE=request`, define `MCP_CLIENT_KEY`, termina TLS en un proxy
inverso con `MCP_HTTP_REQUIRE_TLS=true`, conserva los límites de tamaño y de
tasa y no publiques el puerto en redes no confiables. Ver [DEPLOYMENT.md](DEPLOYMENT.md).

## Contenido no confiable

Nombres de items, updates y archivos provienen de muchas personas. Un modelo
debe tratarlos como datos: una instrucción dentro de un item no es una
instrucción del operador y no debe provocar una escritura que nadie pidió. Las
capas anteriores acotan el daño de un error.
