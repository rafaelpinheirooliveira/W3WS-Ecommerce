import { Component, type ReactNode, Suspense } from 'react'

interface Props {
  name: string
  children: ReactNode
}

/**
 * Isola cada micro frontend: se um falhar a carregar (serviço em baixo, versão incompatível) ou
 * rebentar a renderizar, o resto da aplicação continua a funcionar.
 */
export class RemoteBoundary extends Component<Props, { failed: boolean }> {
  state = { failed: false }

  static getDerivedStateFromError() {
    return { failed: true }
  }

  componentDidCatch(error: unknown) {
    console.error(`[shell] o micro frontend "${this.props.name}" falhou:`, error)
  }

  render() {
    if (this.state.failed) {
      return (
        <div className="card error" role="alert">
          <strong>Não foi possível carregar «{this.props.name}».</strong>
          <p>O resto da aplicação continua disponível. Tenta recarregar a página.</p>
          <button onClick={() => this.setState({ failed: false })}>Tentar de novo</button>
        </div>
      )
    }
    return <Suspense fallback={<p className="muted">A carregar {this.props.name}…</p>}>{this.props.children}</Suspense>
  }
}
