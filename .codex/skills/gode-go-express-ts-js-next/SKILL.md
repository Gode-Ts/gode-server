---
name: gode-go-express-ts-js-next
description: "Work in Gode's Go, Express-style HTTP, TypeScript, JavaScript and Next.js repositories, routing to the actual installed stack and contracts."
---
# Go, Express, TypeScript, JavaScript y Next.js

Primero identificá lo que realmente usa el repo por go.mod, package.json, lockfile, tsconfig, configuración de Next y CI. No instales ni migres frameworks o dependencias por aplicar esta skill; Express y Next solo se usan donde corresponda.

## Go y GoPress
- Validá context cancellation, ownership de goroutines, cierre de recursos y propagación de errores; elegí interfaces en el consumidor cuando haya un contrato real. Verificá gofmt, pruebas y, para cambios concurrentes, race/bench según los comandos del repo.
- Para un framework HTTP, probá orden de middleware, short-circuiting, parámetros, 404/405, errores y escritura única de la respuesta. Usá pruebas locales con entradas inocuas; verificá si GoPress documenta compatibilidad con Express antes de prometerla.

## Express, TypeScript y JavaScript
- Si existe Express, confirmá la versión antes de asumir manejo de async, routing o sintaxis. Asegurá orden de middleware y handler de errores; validá payloads en runtime, no solo con tipos.
- Respeta ESM/CJS, tsconfig, exports y estrategia de build del repo. Evitá any o casts para encubrir un límite no validado; probá imports desde el paquete realmente compilado y los casos de error públicos.
- Fijate si un patrón exige Node o browser. No conviertas un proyecto Go a Express ni confundas JavaScript de salida del compilador con el código del sitio.

## Next.js
- Confirmá versión y router. Con App Router, conservá la frontera servidor/cliente, secretos solo del lado servidor y reglas de caché/revalidación de esa versión. No agregues use client más arriba de lo necesario.
- Para landing/docs, verificá build, rutas, enlaces y ejemplos en la versión documentada. Comprobá el resultado después de compilar, no solo mientras corre el servidor de desarrollo.
