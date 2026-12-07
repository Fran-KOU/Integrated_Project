import os
import sqlite3
from datetime import datetime, timedelta, timezone
from typing import List, Optional

import bcrypt
import jwt
from fastapi import Depends, FastAPI, Header, HTTPException, status
from pydantic import BaseModel

JWT_SECRET = os.getenv("JWT_SECRET", "clave_desarrollo_cambiar_en_env")
JWT_ALGORITHM = "HS256"
TOKEN_EXPIRE_MINUTES = int(os.getenv("TOKEN_EXPIRE_MINUTES", "30"))
DB_PATH = os.getenv("AUTH_DB_PATH", "./data/usuarios_auth.db")
MAX_INTENTOS_FALLIDOS = 5
BLOQUEO_MINUTOS = 15

app = FastAPI(title="Servicio de Autenticación - Proyecto Integrador")


def get_db():
    os.makedirs(os.path.dirname(DB_PATH), exist_ok=True)
    conn = sqlite3.connect(DB_PATH)
    conn.row_factory = sqlite3.Row
    return conn


def registrar_auditoria(conn: sqlite3.Connection, actor: str, evento: str, detalle: str = ""):
    ahora = datetime.now(timezone.utc).strftime("%Y-%m-%d %H:%M:%S")
    conn.execute(
        "INSERT INTO auditoria (fecha, actor, evento, detalle) VALUES (?, ?, ?, ?)",
        (ahora, actor, evento, detalle),
    )


def inicializar_db():
    conn = get_db()
    try:
        conn.executescript(
            """
            CREATE TABLE IF NOT EXISTS usuarios (
                id INTEGER PRIMARY KEY AUTOINCREMENT,
                username TEXT UNIQUE NOT NULL,
                password_hash TEXT NOT NULL,
                rol TEXT NOT NULL DEFAULT 'empleado',
                intentos_fallidos INTEGER NOT NULL DEFAULT 0,
                bloqueado_hasta TEXT
            );

            CREATE TABLE IF NOT EXISTS auditoria (
                id INTEGER PRIMARY KEY AUTOINCREMENT,
                fecha TEXT NOT NULL,
                actor TEXT NOT NULL,
                evento TEXT NOT NULL,
                detalle TEXT
            );
            """
        )

        # Usuarios de prueba ficticios precargados para pruebas inmediatas
        usuarios_demo = [
            ("admin@empresa.ec", "Admin1234!", "administrador"),
            ("empleado1@empresa.ec", "Empleado123!", "empleado"),
            ("empleado2@empresa.ec", "Empleado123!", "empleado"),
            ("empleado3@empresa.ec", "Empleado123!", "empleado"),
            ("directivo1@empresa.ec", "Directivo123!", "directivo"),
        ]

        for correo, clave_plana, rol in usuarios_demo:
            existe = conn.execute(
                "SELECT 1 FROM usuarios WHERE username = ?", (correo,)
            ).fetchone()
            if not existe:
                hashed = bcrypt.hashpw(
                    clave_plana.encode("utf-8"), bcrypt.gensalt(rounds=12)
                ).decode("utf-8")
                conn.execute(
                    "INSERT INTO usuarios (username, password_hash, rol) VALUES (?, ?, ?)",
                    (correo, hashed, rol),
                )
        conn.commit()
    finally:
        conn.close()


@app.on_event("startup")
def on_startup():
    inicializar_db()


class LoginInput(BaseModel):
    username: Optional[str] = None
    correo: Optional[str] = None
    password: str


class CrearUsuarioInput(BaseModel):
    username: str
    password: str
    rol: str = "empleado"


def crear_token(username: str, rol: str) -> str:
    exp = datetime.now(timezone.utc) + timedelta(minutes=TOKEN_EXPIRE_MINUTES)
    payload = {
        "sub": username,
        "usuario": username,
        "rol": rol,
        "exp": exp,
    }
    return jwt.encode(payload, JWT_SECRET, algorithm=JWT_ALGORITHM)


def decodificar_token(authorization: Optional[str] = Header(default=None)) -> dict:
    if not authorization or not authorization.startswith("Bearer "):
        raise HTTPException(
            status_code=status.HTTP_401_UNAUTHORIZED, detail="token requerido"
        )
    token = authorization.split(" ", 1)[1].strip()
    try:
        return jwt.decode(token, JWT_SECRET, algorithms=[JWT_ALGORITHM])
    except jwt.PyJWTError:
        raise HTTPException(
            status_code=status.HTTP_401_UNAUTHORIZED,
            detail="token invalido o expirado",
        )


@app.get("/health")
def health():
    return {"estado": "activo"}


@app.post("/login")
def login(datos: LoginInput):
    usuario = (datos.username or datos.correo or "").strip().lower()
    if not usuario or not datos.password:
        raise HTTPException(
            status_code=status.HTTP_401_UNAUTHORIZED,
            detail="usuario o contraseña incorrectos",
        )

    conn = get_db()
    try:
        fila = conn.execute(
            "SELECT * FROM usuarios WHERE username = ?", (usuario,)
        ).fetchone()

        if not fila:
            registrar_auditoria(conn, usuario, "login_fallido", "usuario inexistente")
            conn.commit()
            raise HTTPException(
                status_code=status.HTTP_401_UNAUTHORIZED,
                detail="usuario o contraseña incorrectos",
            )

        ahora = datetime.now(timezone.utc)
        if fila["bloqueado_hasta"]:
            bloqueo_dt = datetime.fromisoformat(fila["bloqueado_hasta"])
            if ahora < bloqueo_dt:
                restantes = int((bloqueo_dt - ahora).total_seconds())
                registrar_auditoria(conn, usuario, "login_rechazado", "cuenta bloqueada")
                conn.commit()
                raise HTTPException(
                    status_code=status.HTTP_423_LOCKED,
                    detail=f"cuenta bloqueada temporalmente ({restantes} s restantes)",
                )
            else:
                conn.execute(
                    "UPDATE usuarios SET intentos_fallidos = 0, bloqueado_hasta = NULL WHERE username = ?",
                    (usuario,),
                )

        if not bcrypt.checkpw(
            datos.password.encode("utf-8"), fila["password_hash"].encode("utf-8")
        ):
            nuevos_intentos = fila["intentos_fallidos"] + 1
            if nuevos_intentos >= MAX_INTENTOS_FALLIDOS:
                hasta = (ahora + timedelta(minutes=BLOQUEO_MINUTOS)).isoformat()
                conn.execute(
                    "UPDATE usuarios SET intentos_fallidos = ?, bloqueado_hasta = ? WHERE username = ?",
                    (nuevos_intentos, hasta, usuario),
                )
                registrar_auditoria(
                    conn, usuario, "cuenta_bloqueada", "5 fallos consecutivos"
                )
            else:
                conn.execute(
                    "UPDATE usuarios SET intentos_fallidos = ? WHERE username = ?",
                    (nuevos_intentos, usuario),
                )
                registrar_auditoria(
                    conn, usuario, "login_fallido", f"intento {nuevos_intentos}"
                )
            conn.commit()
            raise HTTPException(
                status_code=status.HTTP_401_UNAUTHORIZED,
                detail="usuario o contraseña incorrectos",
            )

        conn.execute(
            "UPDATE usuarios SET intentos_fallidos = 0, bloqueado_hasta = NULL WHERE username = ?",
            (usuario,),
        )
        registrar_auditoria(conn, usuario, "login_exitoso", "")
        conn.commit()

        token = crear_token(fila["username"], fila["rol"])
        return {
            "access_token": token,
            "token_type": "bearer",
            "expira_en_segundos": TOKEN_EXPIRE_MINUTES * 60,
            "usuario": fila["username"],
            "rol": fila["rol"],
        }
    finally:
        conn.close()


@app.get("/auth/verify")
def verify(payload: dict = Depends(decodificar_token)):
    return {
        "valido": True,
        "usuario": payload.get("usuario"),
        "rol": payload.get("rol"),
    }


@app.get("/usuarios/existe/{correo}")
def usuario_existe(correo: str):
    correo = correo.strip().lower()
    conn = get_db()
    try:
        fila = conn.execute(
            "SELECT 1 FROM usuarios WHERE username = ? AND rol != 'administrador'",
            (correo,),
        ).fetchone()
        if not fila:
            raise HTTPException(status_code=404, detail="destinatario no encontrado")
        return {"existe": True}
    finally:
        conn.close()


@app.get("/admin/usuarios/bloqueados", response_model=List[str])
def listar_bloqueados(payload: dict = Depends(decodificar_token)):
    if payload.get("rol") != "administrador":
        raise HTTPException(status_code=status.HTTP_403_FORBIDDEN, detail="prohibido")

    conn = get_db()
    try:
        ahora = datetime.now(timezone.utc)
        filas = conn.execute(
            "SELECT username, bloqueado_hasta FROM usuarios WHERE bloqueado_hasta IS NOT NULL"
        ).fetchall()
        bloqueados = [
            f["username"]
            for f in filas
            if datetime.fromisoformat(f["bloqueado_hasta"]) > ahora
        ]
        return bloqueados
    finally:
        conn.close()


@app.post("/admin/usuarios/{correo}/desbloquear")
def desbloquear_usuario(correo: str, payload: dict = Depends(decodificar_token)):
    conn = get_db()
    try:
        if payload.get("rol") != "administrador":
            registrar_auditoria(
                conn,
                payload.get("usuario", "desconocido"),
                "acceso_denegado",
                "funcion administrativa",
            )
            conn.commit()
            raise HTTPException(status_code=status.HTTP_403_FORBIDDEN, detail="prohibido")

        correo = correo.strip().lower()
        fila = conn.execute(
            "SELECT 1 FROM usuarios WHERE username = ?", (correo,)
        ).fetchone()
        if not fila:
            raise HTTPException(status_code=404, detail="usuario no encontrado")

        conn.execute(
            "UPDATE usuarios SET intentos_fallidos = 0, bloqueado_hasta = NULL WHERE username = ?",
            (correo,),
        )
        registrar_auditoria(
            conn, payload.get("usuario", "admin"), "admin_desbloquear", correo
        )
        conn.commit()
        return {"mensaje": "cuenta desbloqueada"}
    finally:
        conn.close()