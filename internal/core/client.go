package core

func (r *reader) CloseAll() {
	r.Mu.Lock()
	defer r.Mu.Unlock()
	for id, session := range r.open {
		session.Close()
		delete(r.open, id)
	}
}
