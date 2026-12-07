package dominio

import "errors"

// Buzon agrupa los mensajes recibidos y enviados de un usuario propietario.
type Buzon struct {
	propietario string
	recibidos   []Mensaje
	enviados    []Mensaje
}

func NuevoBuzon(propietario string) *Buzon {
	return &Buzon{
		propietario: propietario,
		recibidos:   make([]Mensaje, 0),
		enviados:    make([]Mensaje, 0),
	}
}

func (b *Buzon) Propietario() string {
	return b.propietario
}

func (b *Buzon) AgregarRecibido(msg Mensaje) error {
	if err := msg.ValidarCampos(); err != nil {
		return err
	}
	b.recibidos = append(b.recibidos, msg)
	return nil
}

func (b *Buzon) AgregarEnviado(msg Mensaje) error {
	if err := msg.ValidarCampos(); err != nil {
		return err
	}
	b.enviados = append(b.enviados, msg)
	return nil
}

func (b *Buzon) ListarRecibidos() ([]Mensaje, error) {
	copia := make([]Mensaje, len(b.recibidos))
	copy(copia, b.recibidos)
	return copia, nil
}

func (b *Buzon) ListarEnviados() ([]Mensaje, error) {
	copia := make([]Mensaje, len(b.enviados))
	copy(copia, b.enviados)
	return copia, nil
}

func (b *Buzon) BuscarMensajePorID(id string) (*Mensaje, error) {
	for i := range b.recibidos {
		if b.recibidos[i].ID == id {
			return &b.recibidos[i], nil
		}
	}
	for i := range b.enviados {
		if b.enviados[i].ID == id {
			return &b.enviados[i], nil
		}
	}
	return nil, errors.New("mensaje no encontrado en el buzón")
}

func (b *Buzon) EliminarMensaje(id string) error {
	for i := range b.recibidos {
		if b.recibidos[i].ID == id {
			b.recibidos = append(b.recibidos[:i], b.recibidos[i+1:]...)
			return nil
		}
	}
	for i := range b.enviados {
		if b.enviados[i].ID == id {
			b.enviados = append(b.enviados[:i], b.enviados[i+1:]...)
			return nil
		}
	}
	return errors.New("no se encontró el mensaje a eliminar")
}